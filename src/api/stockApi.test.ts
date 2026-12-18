import assert from 'node:assert/strict';
import test from 'node:test';
import { MockApi } from './mockApi';

test('MockApi tracks couriered stock and charges allocated items on one draft invoice', async () => {
  const api = new MockApi(undefined, '2026-11-08');
  const client = await api.createClient({ name: 'Stock Client' });
  const items = await api.createStockIntake({
    source: 'purchase',
    supplier: 'Parts Shop',
    couriered: true,
    courierCostCents: 1000,
    items: [
      { description: 'SSD', quantity: 2, unitCostCents: 10000, markupPercent: 10 },
      { description: 'RAM', quantity: 1, unitCostCents: 10000, markupPercent: 8 },
    ],
  });

  assert.ok(items[0].supplierId);
  assert.equal(items[1].supplierId, items[0].supplierId);
  assert.equal(items[0].courierAllocatedCents, 667);
  assert.equal(items[1].courierAllocatedCents, 333);
  const first = await api.allocateStock(items[0].id, client.id, 1);
  assert.equal(first.item.quantityAvailable, 1);
  assert.equal(first.document.type, 'invoice');
  assert.equal(first.document.lines[0].unitPriceCents, 11367);
  assert.equal(first.document.lines[0].description, 'SSD');

  const second = await api.allocateStock(items[0].id, client.id, 1);
  assert.equal(second.document.id, first.document.id);
  assert.equal(second.document.lines[1].unitPriceCents, 11366);

  await assert.rejects(api.allocateStock(items[0].id, client.id, 1), /available stock/i);
  const inventory = await api.listStockItems();
  assert.equal(inventory[0].quantityAvailable, 0);
});

test('MockApi accepts existing stock without courier details and validates markup', async () => {
  const api = new MockApi(undefined, '2026-11-08');
  const [item] = await api.createStockIntake({
    source: 'on_hand',
    supplier: '',
    couriered: false,
    courierCostCents: 0,
    items: [{ description: 'Mouse', quantity: 1, unitCostCents: 1000, markupPercent: 8 }],
  });
  assert.equal(item.source, 'on_hand');
  assert.equal(item.supplierId, '');
  assert.equal(item.courierAllocatedCents, 0);

  await assert.rejects(api.createStockIntake({
    source: 'on_hand',
    supplier: '',
    couriered: false,
    courierCostCents: 0,
    items: [{ description: 'Bad markup', quantity: 1, unitCostCents: 1000, markupPercent: 11 }],
  }), /markup/i);
});

test('MockApi prevents duplicate stock intake retries and rejects idempotency key reuse', async () => {
  const api = new MockApi(undefined, '2026-11-08');
  const intake = {
    source: 'purchase' as const,
    supplier: 'Parts Shop',
    couriered: false,
    courierCostCents: 0,
    items: [{ description: ' SSD ', quantity: 2, unitCostCents: 10000, markupPercent: 9 }],
    idempotencyKey: 'stock-intake-mock-001',
  };
  const first = await api.createStockIntake(intake);
  const replay = await api.createStockIntake(intake);
  assert.equal(first.length, 1);
  assert.equal(replay.length, 1);
  assert.equal(replay[0].id, first[0].id);
  assert.equal(replay[0].intakeId, first[0].intakeId);

  await assert.rejects(
    api.createStockIntake({ ...intake, items: [{ ...intake.items[0], description: 'RAM' }] }),
    (error: unknown) => error instanceof Error && /different stock intake/i.test(error.message),
  );
  await assert.rejects(
    api.createStockIntake({ ...intake, idempotencyKey: '        ' }),
    (error: unknown) => error instanceof Error && /invalid stock intake idempotency key/i.test(error.message),
  );
  assert.equal((await api.listStockItems()).length, 1);
});

test('MockApi prevents duplicate stock allocation retries and rejects idempotency key reuse', async () => {
  const api = new MockApi(undefined, '2026-11-08');
  const client = await api.createClient({ name: 'Allocation Retry Client' });
  const [item] = await api.createStockIntake({
    source: 'on_hand',
    supplier: '',
    couriered: false,
    courierCostCents: 0,
    items: [{ description: 'SSD', quantity: 3, unitCostCents: 10000, markupPercent: 9 }],
  });
  const first = await api.allocateStock(item.id, client.id, 1, 'stock-allocation-mock-001');
  const replay = await api.allocateStock(item.id, client.id, 1, 'stock-allocation-mock-001');
  assert.equal(first.document.id, replay.document.id);
  assert.equal(first.item.quantityAvailable, 2);
  assert.equal(replay.item.quantityAvailable, 2);
  assert.equal(replay.document.lines.length, 1);

  await assert.rejects(
    api.allocateStock(item.id, client.id, 2, 'stock-allocation-mock-001'),
    (error: unknown) => error instanceof Error && /different stock allocation/i.test(error.message),
  );
  await assert.rejects(
    api.allocateStock(item.id, client.id, 1, '        '),
    (error: unknown) => error instanceof Error && /invalid stock allocation idempotency key/i.test(error.message),
  );
  assert.equal((await api.listStockItems())[0].quantityAvailable, 2);
});


test('MockApi records idempotent stock write-offs and stock-count corrections without undercutting allocations', async () => {
  const api = new MockApi(undefined, '2026-11-08');
  const client = await api.createClient({ name: 'Adjustment Client' });
  const [item] = await api.createStockIntake({ source: 'on_hand', supplier: '', couriered: false, courierCostCents: 0, items: [{ description: 'Adjustment SSD', quantity: 5, unitCostCents: 10000, markupPercent: 9 }] });
  const input = { kind: 'damaged' as const, quantityDelta: -2, reason: 'Failed inspection', idempotencyKey: 'stock-adjustment-mock-001' };
  const first = await api.adjustStock(item.id, input);
  const replay = await api.adjustStock(item.id, input);
  assert.equal(first.adjustment.id, replay.adjustment.id);
  assert.equal(first.item.quantityAvailable, 3);
  const assigned = await api.allocateStock(item.id, client.id, 2);
  assert.equal(assigned.item.quantityAvailable, 1);
  await assert.rejects(api.adjustStock(item.id, { kind: 'lost', quantityDelta: -2, reason: 'Missing', idempotencyKey: 'stock-adjustment-mock-002' }), /allocated/i);
  const counted = await api.adjustStock(item.id, { kind: 'stock_count', quantityDelta: 1, reason: 'Physical recount', idempotencyKey: 'stock-adjustment-mock-003' });
  assert.equal(counted.item.quantityReceived, 4);
  assert.equal(counted.item.quantityAvailable, 2);
  assert.equal((await api.listStockAdjustments()).length, 2);
  await assert.rejects(api.adjustStock(item.id, { ...input, quantityDelta: -1 }), /different stock adjustment/i);
});

test('MockApi reverses stock allocation once and retains reversal history', async () => {
  const api = new MockApi(undefined, '2026-11-08');
  const client = await api.createClient({ name: 'Reversal Client' });
  const [item] = await api.createStockIntake({
    source: 'on_hand', supplier: '', couriered: false, courierCostCents: 0,
    items: [{ description: 'Reversal SSD', quantity: 2, unitCostCents: 10000, markupPercent: 9 }],
  });
  const assigned = await api.allocateStock(item.id, client.id, 1);
  const [allocation] = await api.listStockAllocations();
  assert.ok(allocation);
  assert.equal(allocation.reversedAt, null);
  const reversed = await api.reverseStockAllocation(allocation.id, 'Client cancelled', 'stock-reversal-mock-001');
  assert.equal(reversed.item.quantityAvailable, 2);
  assert.equal(reversed.document.lines.length, 0);
  const history = await api.listStockAllocations();
  assert.equal(history.length, 1);
  assert.ok(history[0].reversedAt);
  const replay = await api.reverseStockAllocation(allocation.id, 'Client cancelled', 'stock-reversal-mock-001');
  assert.equal(replay.item.quantityAvailable, 2);
  await assert.rejects(
    api.reverseStockAllocation(allocation.id, 'Different reason', 'stock-reversal-mock-001'),
    /different stock reversal/i,
  );
  assert.equal((await api.listStockItems())[0].quantityAvailable, 2);
  assert.equal(assigned.document.lines.length, 1);
});

test('MockApi reserves supplier returns, releases rejected goods and preserves status history', async () => {
  const api = new MockApi(undefined, '2026-11-08');
  const [item] = await api.createStockIntake({
    source: 'purchase', supplier: 'Return Supplier', couriered: false, courierCostCents: 0,
    items: [{ description: 'Return SSD', quantity: 5, unitCostCents: 10000, markupPercent: 9 }],
  });
  const input = { stockItemId: item.id, quantity: 2, reason: 'Incorrect model supplied' };
  const first = await api.createSupplierReturn(input, 'supplier-return-mock-001');
  const replay = await api.createSupplierReturn(input, 'supplier-return-mock-001');
  assert.equal(first.id, replay.id);
  assert.equal((await api.listStockItems())[0].quantityAvailable, 3);
  await assert.rejects(api.createSupplierReturn({ ...input, quantity: 4 }, 'supplier-return-mock-002'), /unallocated stock/i);
  await api.setSupplierReturnStatus(first.id, 'approved', 'RMA approved');
  const courier=await api.createCourier({name:'Return Courier',phone:'',email:'',accountNumber:'',trackingUrl:'',notes:''});
  const dispatch=await api.createSupplierReturnDispatch(first.id,{courierId:courier.id,waybill:'RET-MOCK-001'},'supplier-return-dispatch-mock-001');
  assert.equal(dispatch.status,'booked');
  const proof=await api.uploadSupplierReturnDispatchProof(dispatch.id,'dispatch',new File(['%PDF-1.4 mock proof'],'dispatch.pdf',{type:'application/pdf'}));
  assert.equal(proof.proofType,'dispatch');
  assert.equal((await api.downloadSupplierReturnDispatchProof(proof.id)).size,proof.sizeBytes);
  const collectedDispatch=await api.setSupplierReturnDispatchStatus(dispatch.id,'collected','Courier collected parcel');
  const collectedReplay=await api.setSupplierReturnDispatchStatus(dispatch.id,'collected','Courier collected parcel');
  assert.equal(collectedReplay.events.length,collectedDispatch.events.length);
  await api.setSupplierReturnDispatchStatus(dispatch.id,'in_transit','Courier scan received');
  await api.setSupplierReturnDispatchStatus(dispatch.id,'delivered','Supplier received parcel');
  let stock = (await api.listStockItems())[0];
  assert.equal(stock.quantityReceived, 3);
  assert.equal(stock.quantityAvailable, 3);
  await api.setSupplierReturnStatus(first.id, 'rejected', 'Supplier returned goods');
  stock = (await api.listStockItems())[0];
  assert.equal(stock.quantityReceived, 5);
  assert.equal(stock.quantityAvailable, 5);
  const history = await api.listSupplierReturns();
  assert.equal(history[0].status, 'rejected');
  assert.equal(history[0].events.length, 4);
  await assert.rejects(api.setSupplierReturnStatus(first.id, 'approved', 'Invalid rewind'), /transition/i);
});

test('MockApi reserves customer stock, expires holds, releases stock and converts atomically to allocation', async () => {
  const api = new MockApi(undefined, '2026-11-08');
  const client = await api.createClient({ name: 'Reservation Client' });
  const [item] = await api.createStockIntake({ source: 'on_hand', supplier: '', couriered: false, courierCostCents: 0, items: [{ description: 'Reservation SSD', quantity: 5, unitCostCents: 10000, markupPercent: 9 }] });
  const first = await api.createStockReservation({ stockItemId: item.id, clientId: client.id, quantity: 3, reason: 'Client accepted quote' }, 'stock-reservation-mock-001');
  const replay = await api.createStockReservation({ stockItemId: item.id, clientId: client.id, quantity: 3, reason: 'Client accepted quote' }, 'stock-reservation-mock-001');
  assert.equal(first.id, replay.id);
  assert.equal((await api.listStockItems())[0].quantityAvailable, 2);
  await assert.rejects(api.allocateStock(item.id, client.id, 3), /available stock/i);
  await api.setStockReservationStatus(first.id, 'released', 'Client postponed repair');
  assert.equal((await api.listStockItems())[0].quantityAvailable, 5);
  const conversionHold = await api.createStockReservation({ stockItemId: item.id, clientId: client.id, quantity: 2, reason: 'Part reserved for repair' }, 'stock-reservation-mock-002');
  const converted = await api.convertStockReservation(conversionHold.id, 'stock-reservation-convert-mock-001');
  assert.equal(converted.reservation.status, 'converted');
  assert.ok(converted.reservation.allocationId);
  assert.equal(converted.allocation.item.quantityAvailable, 3);
  const conversionReplay = await api.convertStockReservation(conversionHold.id, 'stock-reservation-convert-mock-001');
  assert.equal(conversionReplay.reservation.allocationId, converted.reservation.allocationId);
  assert.equal((await api.listStockAllocations()).length, 1);
  const expiry = await api.createStockReservation({ stockItemId: item.id, clientId: client.id, quantity: 1, reason: 'Temporary hold', expiresAt: new Date(Date.now() + 1100).toISOString() }, 'stock-reservation-mock-003');
  await new Promise((resolve) => setTimeout(resolve, 1200));
  const history = await api.listStockReservations();
  assert.equal(history.find((row) => row.id === expiry.id)?.status, 'expired');
  assert.equal((await api.listStockItems())[0].quantityAvailable, 3);
});

test('MockApi tracks serialized units, allocation reversals, warranty transitions and event idempotency', async () => {
  const api=new MockApi(undefined,'2026-12-18');
  const client=await api.createClient({name:'Serial Client'});
  const [item]=await api.createStockIntake({source:'purchase',supplier:'Serial Supplier',couriered:false,courierCostCents:0,items:[{description:'Serialized Laptop',quantity:2,unitCostCents:500000,markupPercent:10,serialNumbers:['LAPTOP-SN-001','LAPTOP-SN-002'],warrantyMonths:24,warrantyTerms:'24-month manufacturer warranty'}]});
  assert.equal(item.serialTrackingEnabled,true);
  let serials=await api.listStockSerials();
  assert.equal(serials.length,2);
  assert.equal(serials[0].warrantyTerms,'24-month manufacturer warranty');
  assert.ok(serials[0].warrantyEnd);
  const allocation=await api.allocateStock(item.id,client.id,1,'serial-allocation-mock-001');
  assert.equal(allocation.allocationId!==undefined,true);
  serials=await api.listStockSerials();
  const allocated=serials.find((serial)=>serial.status==='allocated');
  assert.ok(allocated?.allocationId);
  const allocationRows=await api.listStockAllocations();
  const reversal=await api.reverseStockAllocation(allocationRows[0].id,'Client cancelled','serial-reversal-mock-001');
  assert.ok(reversal.reversedAt);
  serials=await api.listStockSerials();
  assert.equal(serials.filter((serial)=>serial.status==='available').length,2);
  const target=serials[0];
  const opened=await api.recordStockSerialEvent(target.id,{eventType:'warranty_claim_opened',note:'Device will not power on'},'serial-warranty-open-001');
  assert.equal(opened.warrantyStatus,'open');
  const replay=await api.recordStockSerialEvent(target.id,{eventType:'warranty_claim_opened',note:'Device will not power on'},'serial-warranty-open-001');
  assert.equal(replay.events.length,opened.events.length);
  await assert.rejects(api.recordStockSerialEvent(target.id,{eventType:'repair_returned',note:'Not sent for repair'},'serial-warranty-invalid-001'),/repair/i);
  const repaired=await api.recordStockSerialEvent(target.id,{eventType:'repair_sent',note:'Sent to authorised repair centre'},'serial-warranty-send-001');
  assert.equal(repaired.warrantyStatus,'in_repair');
  const returned=await api.recordStockSerialEvent(target.id,{eventType:'repair_returned',note:'Mainboard replaced'},'serial-warranty-return-001');
  assert.equal(returned.warrantyStatus,'repaired');
  const closed=await api.recordStockSerialEvent(target.id,{eventType:'warranty_closed',note:'Tested and returned to service'},'serial-warranty-close-001');
  assert.equal(closed.warrantyStatus,'closed');
  await assert.rejects(api.recordStockSerialEvent(target.id,{eventType:'note',note:'Different note'},'serial-warranty-open-001'),/different serial event/i);
});
