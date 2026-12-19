import test from 'node:test';
import assert from 'node:assert/strict';
import { ApiClient } from './client.ts';
import { MockApi } from './mockApi.ts';
import { HttpApi } from './httpApi.ts';
import { RawSeedData } from './seedLoader.ts';
import rawSeedData from '../../seed/seed.json';
import { ApiError, ContractInput } from './types.ts';

function runApiContractSuite(name: string, createClient: () => ApiClient) {
  test(`[${name}] Contract create, filter, edit and lifecycle workflow`, async () => {
    const api = createClient();
    const client = await api.createClient({ name: 'Contract Workflow Client' });
    const created = await api.createContract({
      clientId: client.id, title: 'Managed workstation support', status: 'draft',
      startDate: '2026-12-01', endDate: null, billingCycle: 'monthly', billingDay: 5,
      amountCents: 125000, description: 'Remote support and maintenance', notes: 'Test record',
    });
    assert.equal(created.clientId, client.id);
    assert.equal(created.clientName, client.name);
    assert.equal(created.status, 'draft');
    assert.deepEqual(created.documents, []);

    const filtered = await api.listContracts({ status: 'draft', clientId: client.id });
    assert.equal(filtered.length, 1);
    assert.equal(filtered[0].id, created.id);
    assert.equal((await api.getContract(created.id)).title, created.title);

    const updated = await api.updateContract(created.id, {
      clientId: client.id, title: 'Managed workstation support plus', status: 'draft',
      startDate: '2026-12-01', endDate: '2027-12-01', billingCycle: 'quarterly', billingDay: 10,
      amountCents: 150000, description: 'Updated scope', notes: 'Updated note',
    });
    assert.equal(updated.title, 'Managed workstation support plus');
    assert.equal(updated.amountCents, 150000);
    assert.equal(updated.billingCycle, 'quarterly');

    assert.equal((await api.setContractStatus(created.id, 'active')).status, 'active');
    assert.equal((await api.setContractStatus(created.id, 'paused')).status, 'paused');
    assert.equal((await api.setContractStatus(created.id, 'active')).status, 'active');
    assert.equal((await api.setContractStatus(created.id, 'ended')).status, 'ended');
    await assert.rejects(() => api.updateContract(created.id, {
      clientId: client.id, title: 'Cannot edit ended', status: 'ended',
      startDate: '2026-12-01', endDate: '2027-12-01', billingCycle: 'quarterly', billingDay: 10,
      amountCents: 150000, description: '', notes: '',
    }));
    await assert.rejects(() => api.setContractStatus(created.id, 'active'));
  });

  test('[contract creation retries are idempotent]', async () => {
    const api = createClient();
    const client = await api.createClient({ name: 'Contract Idempotency Client' });
    const input: ContractInput = { idempotencyKey: 'frontend-contract-retry-001', clientId: client.id,
      title: 'Retry-safe agreement', status: 'draft', startDate: '2026-12-01', endDate: null,
      billingCycle: 'monthly', billingDay: 1, amountCents: 45000, description: 'Support', notes: '' };
    const first = await api.createContract(input), retry = await api.createContract(input);
    assert.equal(retry.id, first.id);
    await assert.rejects(() => api.createContract({ ...input, amountCents: 46000 }),
      (err: unknown) => err instanceof ApiError && err.status === 409 && err.code === 'IDEMPOTENCY_KEY_REUSED');
    await assert.rejects(() => api.createContract({ ...input, idempotencyKey: 'short' }),
      (err: unknown) => err instanceof ApiError && err.status === 400);
  });

  test(`[${name}] Contract document upload, listing and retrieval`, async () => {
    const api = createClient();
    const client = await api.createClient({ name: 'Contract Attachment Client' });
    const contract = await api.createContract({
      clientId: client.id, title: 'Signed agreement', status: 'active', startDate: '2026-12-01',
      endDate: null, billingCycle: 'monthly', billingDay: 1, amountCents: 20000, description: '', notes: '',
    });
    const contents = '%PDF-1.7\\nContract attachment test\\n%%EOF';
    const file = new File([contents], 'signed-agreement.pdf', { type: 'application/pdf' });
    const uploaded = await api.uploadContractDocument(contract.id, file, 'signed_contract');
    assert.equal(uploaded.contractId, contract.id);
    assert.equal(uploaded.originalFilename, file.name);
    assert.equal(uploaded.kind, 'signed_contract');
    const listed = await api.listContractDocuments(contract.id);
    assert.equal(listed.length, 1);
    assert.equal(listed[0].id, uploaded.id);
    assert.equal(await (await api.getContractDocumentFile(uploaded.id)).text(), contents);
    await assert.rejects(() => api.listContractDocuments('missing-contract'));
    await assert.rejects(() => api.getContractDocumentFile('missing-contract-document'));
  });

  test(`[${name}] Client CRUD operations`, async () => {
    const api = createClient();
    const initialClients = await api.listClients();
    assert.ok(initialClients.length >= 6);

    // Create client
    const newClient = await api.createClient({
      name: 'Contract Test Corp',
      contact: 'Tester Alice',
      phone: '0829990000',
      email: 'alice@contract.test',
      address: '100 Test Blvd',
      notes: 'Automated contract test client',
    });
    assert.ok(newClient.id);
    assert.equal(newClient.name, 'Contract Test Corp');

    const duplicateMatches = await api.findPotentialDuplicateClients({ name: ' contract   TEST corp ' });
    assert.equal(duplicateMatches.length, 1);
    assert.equal(duplicateMatches[0].client.id, newClient.id);
    assert.ok(duplicateMatches[0].reasons.includes('name/contact'));

    const phoneMatches = await api.findPotentialDuplicateClients({
      name: 'Different Client',
      phone: '082-999-0000',
    });
    assert.equal(phoneMatches[0].client.id, newClient.id);
    assert.ok(phoneMatches[0].reasons.includes('phone'));

    const emailMatches = await api.findPotentialDuplicateClients({
      name: 'Different Client',
      email: 'ALICE@CONTRACT.TEST',
    });
    assert.equal(emailMatches[0].client.id, newClient.id);
    assert.ok(emailMatches[0].reasons.includes('email'));

    // Update client
    const updated = await api.updateClient(newClient.id, {
      contact: 'Tester Bob',
    });
    assert.equal(updated.contact, 'Tester Bob');
    assert.equal(updated.name, 'Contract Test Corp');

    // Validation: empty name throws 400
    await assert.rejects(
      async () => {
        await api.createClient({ name: '' });
      },
      (err: unknown) => {
        const apiErr = err as ApiError;
        assert.equal(apiErr.status, 400);
        return true;
      }
    );

    const history = await api.createDraft({
      type: 'jobcard',
      clientId: newClient.id,
      reference: 'Archive history test',
    });
    await api.archiveClient(newClient.id);
    assert.equal((await api.listClients()).some((client) => client.id === newClient.id), false);
    assert.equal((await api.listArchivedClients()).some((client) => client.id === newClient.id), true);
    const archivedMatches = await api.findPotentialDuplicateClients({ name: 'Contract Test Corp' });
    assert.equal(archivedMatches[0].archived, true);
    assert.equal(
      (await api.updateDraft(history.id, { scope: 'Existing draft remains editable' })).scope,
      'Existing draft remains editable'
    );
    assert.equal((await api.getDocument(history.id)).clientId, newClient.id);
    await assert.rejects(
      async () => await api.createDraft({ type: 'jobcard', clientId: newClient.id, reference: 'Archived client' }),
      (err: unknown) => err instanceof ApiError && err.status === 400
    );

    await api.restoreClient(newClient.id);
    assert.equal((await api.listClients()).some((client) => client.id === newClient.id), true);
    assert.equal((await api.listArchivedClients()).some((client) => client.id === newClient.id), false);
  });

  test(`[${name}] Document draft creation, updating, and issuing sequence`, async () => {
    const api = createClient();
    const clients = await api.listClients();
    const clientId = clients[0].id;

    // 1. Create draft invoice
    const draft = await api.createDraft({
      type: 'invoice',
      clientId,
      reference: 'Contract Test Device',
      scope: 'Diagnostic check',
      lines: [
        { description: 'Testing fee', qty: 1, unitPriceCents: 50000, totalCents: 50000 },
      ],
    });

    assert.equal(draft.type, 'invoice');
    assert.equal(draft.number, null);
    assert.equal(draft.status, 'draft');
    assert.equal(draft.totalCents, 50000);

    // 2. Update draft
    const updatedDraft = await api.updateDraft(draft.id, {
      scope: 'Diagnostic check + thermal paste',
      lines: [
        { description: 'Testing fee', qty: 1, unitPriceCents: 50000, totalCents: 50000 },
        { description: 'Thermal paste', qty: 1, unitPriceCents: 20000, totalCents: 20000 },
      ],
    });
    assert.equal(updatedDraft.totalCents, 70000);

    // 3. Issue document assigns sequential number
    const issued = await api.issueDocument(draft.id, '2026-11-08');
    assert.ok(issued.number);
    assert.match(issued.number, /^INV-2026-\d{3}$/);
    assert.equal(issued.status, 'sent');
    assert.equal(issued.issueDate, '2026-11-08');
    assert.ok(issued.dueDate);
    const settings = await api.getSettings();
    assert.equal(issued.authorization.technicianSignature, settings.person);
    assert.equal(issued.authorization.technicianDate, '2026-11-08');

    const reportFields = {
      intakeItems: [{ label: 'Primary storage', value: '1TB HDD' }],
      diagnosticSections: [{ title: 'Drive health', status: 'PASSED', details: '100% health' }],
      authorization: {
        technicianSignature: 'Tech',
        technicianDate: '2026-10-12',
        clientSignature: 'Client',
        clientDate: '2026-10-12',
      },
    };
    const reportDraft = await api.createDraft(Object.assign({
      type: 'invoice' as const,
      clientId,
      reference: 'Report contract device',
      lines: [{ description: 'Report work', qty: 1, unitPriceCents: 1000, totalCents: 1000 }],
    }, reportFields));
    assert.deepEqual(JSON.parse(JSON.stringify(reportDraft)).intakeItems, reportFields.intakeItems);
    assert.deepEqual(JSON.parse(JSON.stringify(reportDraft)).diagnosticSections, reportFields.diagnosticSections);
    assert.deepEqual(JSON.parse(JSON.stringify(reportDraft)).authorization, reportFields.authorization);

    const reportUpdate = {
      ...reportFields,
      intakeItems: [{ label: 'Accessories', value: 'Carrying bag' }],
    };
    const updatedReport = await api.updateDraft(reportDraft.id, reportUpdate);
    assert.deepEqual(JSON.parse(JSON.stringify(updatedReport)).intakeItems, reportUpdate.intakeItems);
    const issuedReport = await api.issueDocument(reportDraft.id, '2026-11-09');
    assert.equal(issuedReport.authorization.technicianSignature, 'Tech');
    assert.equal(issuedReport.authorization.technicianDate, '2026-10-12');

    // 4. An uncertain issue response can be retried without allocating another number.
    const issueRetryWithDate = await api.issueDocument(draft.id, '2026-11-08');
    const issueRetryWithoutDate = await api.issueDocument(draft.id);
    assert.equal(issueRetryWithDate.number, issued.number);
    assert.equal(issueRetryWithoutDate.number, issued.number);
    await assert.rejects(
      async () => api.issueDocument(draft.id, '2026-11-09'),
      (err: unknown) => err instanceof ApiError && err.status === 409 && err.code === 'ALREADY_ISSUED'
    );

    await assert.rejects(
      async () => {
        await api.updateDraft(draft.id, { scope: 'Attempted edit after issue' });
      },
      (err: unknown) => {
        const apiErr = err as ApiError;
        assert.equal(apiErr.status, 409);
        return true;
      }
    );
  });

  test(`[${name}] Payment effects and overpayment rejection (422)`, async () => {
    const api = createClient();
    const clients = await api.listClients();

    const draft = await api.createDraft({
      type: 'invoice',
      clientId: clients[0].id,
      reference: 'Payment Test Rig',
      lines: [{ description: 'Motherboard Repair', qty: 1, unitPriceCents: 100000, totalCents: 100000 }],
    });
    const issued = await api.issueDocument(draft.id, '2026-11-08');

    // Partial payment: 40000 cents
    const partPaid = await api.addPayment(issued.id, {
      date: '2026-11-08',
      amountCents: 40000,
      method: 'EFT',
      reference: 'PART-1',
    });
    assert.equal(partPaid.payments.length, 1);
    assert.equal(partPaid.status, 'partially_paid');

    // Overpayment rejection: remaining balance is 60000, paying 70000 must reject with 422
    await assert.rejects(
      async () => {
        await api.addPayment(issued.id, {
          date: '2026-11-08',
          amountCents: 70000,
          method: 'EFT',
          reference: 'OVERPAY',
        });
      },
      (err: unknown) => {
        const apiErr = err as ApiError;
        assert.equal(apiErr.status, 422);
        assert.equal(apiErr.code, 'OVERPAYMENT_REJECTED');
        return true;
      }
    );

    await assert.rejects(
      () => api.addPayment(issued.id, { date: '2026-11-08', amountCents: 1000, method: 'Bitcoin', reference: 'INVALID' }),
      (err: unknown) => err instanceof ApiError && err.status === 400 && err.code === 'VALIDATION_FAILED'
    );

    // Final payment of remaining 60000 marks status paid
    const fullPaid = await api.addPayment(issued.id, {
      date: '2026-11-08',
      amountCents: 60000,
      method: 'EFT',
      reference: 'FULL-2',
    });
    assert.equal(fullPaid.payments.length, 2);
    assert.equal(fullPaid.status, 'paid');
  });


  test(`[${name}] Client payment refunds are partial, idempotent and restore invoice balance`,async()=>{
    const api=createClient();
    const client=(await api.listClients())[0];
    const draft=await api.createDraft({type:'invoice',clientId:client.id,reference:'Payment refund test',lines:[{description:'Repair',qty:1,unitPriceCents:100000,totalCents:100000}]});
    const issued=await api.issueDocument(draft.id,'2026-11-08');
    const paid=await api.addPayment(issued.id,{date:'2026-11-08',amountCents:100000,method:'EFT',reference:'REFUND-ORIGINAL'});
    const paymentId=paid.payments[0].id;
    const firstInput={date:'2026-11-08',amountCents:25000,reason:'Part returned'};
    const partial=await api.reversePayment(issued.id,paymentId,firstInput,'contract-refund-key-001');
    assert.equal(partial.status,'partially_paid');
    assert.equal(partial.payments[0].reversedCents,25000);
    assert.equal(partial.payments[0].reversals?.length,1);
    assert.equal(partial.payments.reduce((sum,p)=>sum+p.amountCents-(p.reversedCents||0),0),75000);
    const replay=await api.reversePayment(issued.id,paymentId,firstInput,'contract-refund-key-001');
    assert.equal(replay.payments[0].reversals?.length,1);
    await assert.rejects(()=>api.reversePayment(issued.id,paymentId,{...firstInput,amountCents:20000},'contract-refund-key-001'),(err:unknown)=>err instanceof ApiError&&err.status===409);
    await assert.rejects(()=>api.reversePayment(issued.id,paymentId,{...firstInput,amountCents:75001},'contract-refund-key-002'),(err:unknown)=>err instanceof ApiError&&err.status===422);
    const full=await api.reversePayment(issued.id,paymentId,{date:'2026-11-08',amountCents:75000,reason:'Remaining amount refunded'},'contract-refund-key-003');
    assert.equal(full.status,'sent');
    assert.equal(full.payments[0].reversedCents,100000);
    assert.equal(full.payments[0].reversals?.length,2);
    assert.equal(full.payments.reduce((sum,p)=>sum+p.amountCents-(p.reversedCents||0),0),0);
    const repaid=await api.addPayment(issued.id,{date:'2026-11-09',amountCents:100000,method:'Card',reference:'REPAID'});
    assert.equal(repaid.status,'paid');
  });


  test(`[${name}] Line and document discounts persist and reduce the VAT base`,async()=>{
    const api=createClient();
    const client=(await api.listClients())[0];
    const taxRate=(await api.getSettings()).taxRate;
    const draft=await api.createDraft({type:'invoice',clientId:client.id,reference:'Discount contract',documentDiscountBasisPoints:1000,lines:[
      {description:'Service A',qty:1,unitPriceCents:10000,totalCents:10000,discountBasisPoints:1000},
      {description:'Part B',qty:1,unitPriceCents:5000,totalCents:5000,discountBasisPoints:2000},
    ]});
    const expectedTax=Math.round(11700*taxRate);
    assert.equal(draft.subtotalCents,15000);
    assert.equal(draft.discountCents,3300);
    assert.equal(draft.documentDiscountCents,1300);
    assert.equal(draft.taxCents,expectedTax);
    assert.equal(draft.totalCents,11700+expectedTax);
    assert.equal(draft.lines[0].discountCents,1000);
    assert.equal(draft.lines[0].totalCents,9000);
    const updated=await api.updateDraft(draft.id,{documentDiscountBasisPoints:2000});
    const updatedDocumentDiscount=Math.round(13000*0.2);
    const updatedTaxable=15000-2000-updatedDocumentDiscount;
    assert.equal(updated.documentDiscountBasisPoints,2000);
    assert.equal(updated.documentDiscountCents,updatedDocumentDiscount);
    assert.equal(updated.discountCents,2000+updatedDocumentDiscount);
    assert.equal(updated.totalCents,updatedTaxable+Math.round(updatedTaxable*taxRate));
    await assert.rejects(()=>api.updateDraft(draft.id,{documentDiscountBasisPoints:10001}));
  });

  test(`[${name}] Payment proof upload, listing and retrieval`, async () => {
    const api = createClient();
    const client = (await api.listClients())[0];
    const draft = await api.createDraft({
      type: 'invoice', clientId: client.id, reference: 'Payment proof test',
      lines: [{ description: 'Repair', qty: 1, unitPriceCents: 15000, totalCents: 15000 }],
    });
    const issued = await api.issueDocument(draft.id, '2026-12-17');
    const paid = await api.addPayment(issued.id, {
      date: '2026-12-17', amountCents: 5000, method: 'EFT', reference: 'PROOF-REF',
      idempotencyKey: 'payment-proof-test-001',
    });
    const payment = paid.payments[0];
    assert.ok(payment.id);
    const contents = '%PDF-1.7\\nProof attachment test\\n%%EOF';
    const file = new File([contents], 'bank-receipt.pdf', { type: 'application/pdf' });
    const uploaded = await api.uploadPaymentProof(payment.id, file);
    assert.equal(uploaded.paymentId, payment.id);
    assert.equal(uploaded.originalFilename, file.name);
    const listed = await api.listPaymentProofs(payment.id);
    assert.equal(listed.length, 1);
    assert.equal(listed[0].id, uploaded.id);
    const refreshed = await api.getDocument(issued.id);
    assert.equal(refreshed.payments[0].proofs?.[0].id, uploaded.id);
    assert.equal(await (await api.getPaymentProofFile(uploaded.id)).text(), contents);
    await assert.rejects(() => api.listPaymentProofs('missing-payment'));
    await assert.rejects(() => api.getPaymentProofFile('missing-payment-proof'));
  });


  test(`[${name}] stock intake links an explicitly selected supplier`, async () => {
    const api = createClient();
    const supplier = await api.createSupplier({
      name: 'Stock intake supplier ' + Date.now(), contactPerson: '', phone: '', email: '',
      website: '', accountNumber: '', vatNumber: '', address: '', paymentTermsDays: 0,
      leadTimeDays: 0, notes: '',
    });
    const items = await api.createStockIntake({
      source: 'purchase', supplier: supplier.name, supplierId: supplier.id, couriered: false,
      courierCostCents: 0, idempotencyKey: 'supplier-link-' + Date.now(),
      items: [{ description: 'Selected supplier SSD', quantity: 1, unitCostCents: 10000, markupPercent: 9 }],
    });
    assert.equal(items.length, 1);
    assert.equal(items[0].supplierId, supplier.id);
    assert.equal(items[0].supplier, supplier.name);
  });

  test(`[${name}] Client creation idempotency prevents duplicate retries and rejects key reuse`, async () => {
    const api = createClient();
    const input = {
      name: 'Client Idempotency Contract',
      contact: 'Casey Example',
      phone: '0821234567',
      email: 'casey-idempotency@example.test',
      idempotencyKey: 'contract-client-key-001',
    };
    const first = await api.createClient(input);
    const retry = await api.createClient(input);
    assert.equal(retry.id, first.id);
    assert.equal((await api.listClients()).filter((client) => client.id === first.id).length, 1);
    await assert.rejects(
      () => api.createClient({ ...input, email: 'different@example.test' }),
      (err: unknown) => err instanceof ApiError && err.status === 409 && err.code === 'IDEMPOTENCY_KEY_REUSED'
    );
    await assert.rejects(
      () => api.createClient({ ...input, idempotencyKey: 'bad key' }),
      (err: unknown) => err instanceof ApiError && err.status === 400
    );
  });
  test(`[${name}] Draft creation idempotency prevents duplicate retries and rejects key reuse`, async () => {
    const api = createClient();
    const clients = await api.listClients();
    const draft = {
      type: 'invoice' as const,
      clientId: clients[0].id,
      reference: 'Draft Idempotency Contract',
      lines: [{ description: 'Remote support', qty: 1, unitPriceCents: 25000, totalCents: 25000 }],
      idempotencyKey: 'contract-draft-key-001',
    };
    const first = await api.createDraft(draft);
    const retry = await api.createDraft(draft);
    assert.equal(retry.id, first.id);
    assert.equal((await api.listDocuments()).filter((doc) => doc.reference === draft.reference).length, 1);

    await assert.rejects(
      () => api.createDraft({ ...draft, reference: 'Different payload' }),
      (err: unknown) => err instanceof ApiError && err.status === 409 && err.code === 'IDEMPOTENCY_KEY_REUSED'
    );
    await assert.rejects(
      () => api.createDraft({ ...draft, idempotencyKey: 'bad key' }),
      (err: unknown) => err instanceof ApiError && err.status === 400
    );
  });
  test(`[${name}] Payment idempotency prevents duplicate retries and rejects key reuse`, async () => {
    const api = createClient();
    const clients = await api.listClients();
    const draft = await api.createDraft({
      type: 'invoice',
      clientId: clients[0].id,
      reference: 'Payment Idempotency Contract',
      lines: [{ description: 'Remote support', qty: 1, unitPriceCents: 25000, totalCents: 25000 }],
    });
    const issued = await api.issueDocument(draft.id, '2026-11-08');
    const payment = {
      date: '2026-11-08',
      amountCents: 10000,
      method: 'EFT',
      reference: 'RETRY-SAFE-001',
      idempotencyKey: 'contract-payment-key-001',
    };
    const first = await api.addPayment(issued.id, payment);
    const retry = await api.addPayment(issued.id, payment);
    assert.equal(first.payments.length, 1);
    assert.equal(retry.payments.length, 1);
    assert.equal(retry.payments[0].id, first.payments[0].id);

    await assert.rejects(
      () => api.addPayment(issued.id, { ...payment, amountCents: 11000 }),
      (err: unknown) => {
        const apiErr = err as ApiError;
        assert.equal(apiErr.status, 409);
        assert.equal(apiErr.code, 'IDEMPOTENCY_KEY_REUSED');
        return true;
      }
    );
    await assert.rejects(
      () => api.addPayment(issued.id, { ...payment, idempotencyKey: 'bad key' }),
      (err: unknown) => {
        const apiErr = err as ApiError;
        assert.equal(apiErr.status, 400);
        return true;
      }
    );
    await assert.rejects(
      () => api.addPayment(issued.id, { ...payment, idempotencyKey: '        ' }),
      (err: unknown) => {
        const apiErr = err as ApiError;
        assert.equal(apiErr.status, 400);
        return true;
      }
    );
    assert.equal((await api.getDocument(issued.id)).payments.length, 1);
  });

  test(`[${name}] Quotation conversion to invoice`, async () => {
    const api = createClient();
    const clients = await api.listClients();

    const quoDraft = await api.createDraft({
      type: 'quotation',
      clientId: clients[0].id,
      reference: 'Quote convert test',
      scope: 'Network installation',
      lines: [{ description: 'Cable spool', qty: 1, unitPriceCents: 120000, totalCents: 120000 }],
    });
    const quoIssued = await api.issueDocument(quoDraft.id, '2026-11-08');
    assert.match(quoIssued.number!, /^QUO-2026-\d{3}$/);

    // Convert quotation
    const newInvoice = await api.convertQuotation(quoIssued.id);
    assert.equal(newInvoice.type, 'invoice');
    assert.equal(newInvoice.number, null); // draft until issued
    assert.equal(newInvoice.quotationId, quoIssued.id);
    assert.equal(newInvoice.totalCents, 120000);

    // Source quotation must now be 'converted'
    const updatedQuo = await api.getDocument(quoIssued.id);
    assert.equal(updatedQuo.status, 'converted');

    // A retry after an uncertain response returns the original invoice.
    const retriedInvoice = await api.convertQuotation(quoIssued.id);
    assert.equal(retriedInvoice.id, newInvoice.id);
    assert.equal(retriedInvoice.quotationId, quoIssued.id);
  });

  test(`[${name}] Draft archive/delete and quotation revision lifecycle`, async () => {
    const api = createClient();
    const clients = await api.listClients();
    const clientId = clients[0].id;
    const draft = await api.createDraft({ type: 'jobcard', clientId, reference: 'Archive lifecycle' });

    await api.archiveDraft(draft.id);
    assert.equal((await api.listDocuments()).some((doc) => doc.id === draft.id), false);
    assert.equal((await api.listArchivedDocuments()).some((doc) => doc.id === draft.id), true);
    await api.restoreDraft(draft.id);
    await assert.rejects(() => api.deleteDraft(draft.id, false), (err: unknown) =>
      err instanceof ApiError && err.code === 'CONFIRMATION_REQUIRED'
    );
    await api.deleteDraft(draft.id, true);
    await assert.rejects(() => api.getDocument(draft.id), (err: unknown) =>
      err instanceof ApiError && err.status === 404
    );

    const quoteDraft = await api.createDraft({
      type: 'quotation',
      clientId,
      reference: 'Quotation lifecycle',
      lines: [{ description: 'Repair', qty: 1, unitPriceCents: 12500, totalCents: 12500 }],
    });
    const quote = await api.issueDocument(quoteDraft.id, '2026-11-08');
    await assert.rejects(() => api.updateIssuedQuotation(quote.id, { scope: 'Revised' }, false), (err: unknown) =>
      err instanceof ApiError && err.code === 'CONFIRMATION_REQUIRED'
    );
    const revisionInput = { scope: 'Revised', idempotencyKey: 'quotation-revision-contract-001' };
    const revised = await api.updateIssuedQuotation(quote.id, revisionInput, true);
    assert.equal(revised.number, quote.number);
    assert.equal(revised.status, quote.status);
    assert.equal((await api.listQuotationRevisions(quote.id))[0].snapshot.scope, quote.scope);
    const revisionCount = (await api.listQuotationRevisions(quote.id)).length;
    const revisionRetry = await api.updateIssuedQuotation(quote.id, revisionInput, true);
    assert.equal(revisionRetry.id, revised.id);
    assert.equal(revisionRetry.updatedAt, revised.updatedAt);
    assert.equal((await api.listQuotationRevisions(quote.id)).length, revisionCount);
    await assert.rejects(
      () => api.updateIssuedQuotation(quote.id, { ...revisionInput, scope: 'Different payload' }, true),
      (err: unknown) => err instanceof ApiError && err.status === 409 && err.code === 'IDEMPOTENCY_KEY_REUSED'
    );
    await assert.rejects(
      () => api.updateIssuedQuotation(quote.id, { type: 'invoice' }, true),
      (err: unknown) => err instanceof ApiError && err.code === 'VALIDATION_FAILED'
    );
    await assert.rejects(
      () => api.updateIssuedQuotation(quote.id, {
        lines: [{ description: '', qty: 1, unitPriceCents: 0, totalCents: 0 }],
      }, true),
      (err: unknown) => err instanceof ApiError && err.code === 'VALIDATION_FAILED'
    );
    assert.equal((await api.getDocument(quote.id)).type, 'quotation');
    assert.equal((await api.listQuotationRevisions(quote.id)).length, revisionCount);

    const replacement = await api.createReplacementQuotation(quote.id);
    assert.equal(replacement.revisionOfQuotationId, quote.id);
    assert.equal(replacement.totalCents, revised.totalCents);
    await api.issueDocument(replacement.id, '2026-11-09');
    assert.equal((await api.getDocument(quote.id)).status, 'cancelled');
  });

  test(`[${name}] Document export constraints (drafts blocked, issued allowed)`, async () => {
    const api = createClient();
    const clients = await api.listClients();

    const draft = await api.createDraft({
      type: 'invoice',
      clientId: clients[0].id,
      reference: 'Export Test',
      lines: [{ description: 'Part', qty: 1, unitPriceCents: 10000, totalCents: 10000 }],
    });

    // Drafts must not be exported
    await assert.rejects(
      async () => {
        await api.exportDocument(draft.id, 'pdf');
      },
      (err: unknown) => {
        const apiErr = err as ApiError;
        assert.equal(apiErr.status, 400);
        return true;
      }
    );

    // Issue then export
    const issued = await api.issueDocument(draft.id, '2026-11-08');
    const blob = await api.exportDocument(issued.id, 'pdf');
    assert.ok(blob);
    assert.ok(blob.size > 0);
  });

  test(`[${name}] Follow-up date: rules, set, clear and dashboard count`, async () => {
    const api = createClient();
    const clients = await api.listClients();
    const dueCount = async () => (await api.getDashboard()).attention.followUpsDue;
    const before = await dueCount();
    const expectError = (status: number, code: string) => (err: unknown) => {
      const apiErr = err as ApiError;
      assert.equal(apiErr.status, status);
      assert.equal(apiErr.code, code);
      return true;
    };

    const draft = await api.createDraft({
      type: 'invoice',
      clientId: clients[0].id,
      reference: 'Follow-up Test',
      lines: [{ description: 'Service', qty: 1, unitPriceCents: 50000, totalCents: 50000 }],
    });
    assert.equal(draft.followUpDate, null);

    // only issued invoices can carry a follow-up
    await assert.rejects(() => api.setFollowUp(draft.id, '2000-01-01'), expectError(409, 'INVALID_STATE'));
    const issued = await api.issueDocument(draft.id, '2026-11-08');
    assert.equal(issued.followUpDate, null);
    await assert.rejects(() => api.setFollowUp(issued.id, '08/11/2026'), expectError(400, 'VALIDATION_FAILED'));
    await assert.rejects(() => api.setFollowUp('missing-id', '2000-01-01'), expectError(404, 'NOT_FOUND'));

    // a past follow-up date on an unpaid invoice is due now
    const set = await api.setFollowUp(issued.id, '2000-01-01');
    assert.equal(set.followUpDate, '2000-01-01');
    assert.equal(await dueCount(), before + 1);

    // a future one is not due yet
    await api.setFollowUp(issued.id, '2999-01-01');
    assert.equal(await dueCount(), before);

    // paying in full removes it from the due list even if the date has passed
    await api.setFollowUp(issued.id, '2000-01-01');
    assert.equal(await dueCount(), before + 1);
    await api.addPayment(issued.id, { date: '2026-11-08', amountCents: 50000, method: 'EFT' });
    assert.equal(await dueCount(), before);

    // null clears it
    const cleared = await api.setFollowUp(issued.id, null);
    assert.equal(cleared.followUpDate, null);
    assert.equal((await api.getDocument(issued.id)).followUpDate, null);

    // quotations and job cards do not take follow-ups
    const quote = await api.createDraft({
      type: 'quotation',
      clientId: clients[0].id,
      reference: 'Follow-up Quote',
      lines: [{ description: 'Quote', qty: 1, unitPriceCents: 1000, totalCents: 1000 }],
    });
    await assert.rejects(() => api.setFollowUp(quote.id, '2000-01-01'), expectError(400, 'INVALID_DOCUMENT_TYPE'));
  });
  test('[' + name + '] Purchase-line append and catalogue-service append retries are idempotent', async () => {
    const api = createClient();
    const supplier = await api.createSupplier({ name: name + ' Append Retry Supplier', contactPerson: '', phone: '', email: '', website: '', accountNumber: '', vatNumber: '', address: '', paymentTermsDays: 30, leadTimeDays: 0, notes: '' });
    const purchase = await api.createPurchase({
      supplierId: supplier.id, supplierInvoiceNumber: '', orderDate: '2026-12-19',
      expectedDate: null, notes: '', lines: [{ description: 'Existing line', quantity: 1, unitCostCents: 1000, markupPercent: 8, notes: '' }],
    }, 'append-retry-purchase-001');
    const lineInput = { description: 'USB-C adapter', quantity: 2, unitCostCents: 2500, markupPercent: 9, weightGrams: 80, notes: 'Retry safe' };
    const firstPurchase = await api.addPurchaseLine(purchase.id, lineInput, 'append-purchase-line-001');
    const retryPurchase = await api.addPurchaseLine(purchase.id, lineInput, 'append-purchase-line-001');
    assert.equal(firstPurchase.lines.length, 2);
    assert.equal(retryPurchase.lines.length, 2);
    assert.equal(retryPurchase.lines[1].id, firstPurchase.lines[1].id);
    await assert.rejects(() => api.addPurchaseLine(purchase.id, { ...lineInput, quantity: 3 }, 'append-purchase-line-001'),
      (err: unknown) => err instanceof ApiError && err.status === 409 && err.code === 'IDEMPOTENCY_KEY_REUSED');

    const clients = await api.listClients();
    const quote = await api.createDraft({ type: 'quotation', clientId: clients[0].id, reference: 'Service append retry' });
    const service = (await api.listServices()).find((item) => item.code === 'REM-01');
    assert.ok(service);
    const selections = [{ serviceId: service.id, qty: 2 }];
    const firstDocument = await api.addServices(quote.id, selections, 'append-document-services-001');
    const retryDocument = await api.addServices(quote.id, selections, 'append-document-services-001');
    assert.equal(firstDocument.lines.length, 1);
    assert.equal(retryDocument.lines.length, 1);
    assert.equal(retryDocument.lines[0].serviceCode, firstDocument.lines[0].serviceCode);
    await assert.rejects(() => api.addServices(quote.id, [{ serviceId: service.id, qty: 3 }], 'append-document-services-001'),
      (err: unknown) => err instanceof ApiError && err.status === 409 && err.code === 'IDEMPOTENCY_KEY_REUSED');
    await api.archiveDraft(quote.id);
  });

  test(`[${name}] Service catalogue listing and document selection`, async () => {
    const api = createClient();
    const services = await api.listServices();
    const categories = await api.listServiceCategories();
    assert.equal(services.length, 67);
    assert.equal(categories.length, 6);
    const fixed = services.find((service) => service.code === 'REM-01');
    const from = services.find((service) => service.code === 'ONS-01');
    const custom = services.find((service) => service.code === 'ONS-04');
    assert.ok(fixed && from && custom);

    const clients = await api.listClients();
    assert.ok(clients.length > 0);
    let quoteId = '';
    let invoiceId = '';
    try {
      const quote = await api.createDraft({ type: 'quotation', clientId: clients[0].id, reference: 'Catalogue contract test' });
      quoteId = quote.id;
      const serviceSelections = [
        { serviceId: fixed.id, qty: 2 },
        { serviceId: from.id, qty: 1 },
        { serviceId: custom.id, qty: 1 },
      ];
      const updatedQuote = await api.addServices(quote.id, serviceSelections, 'catalogue-selection-retry-001');
      const retriedQuote = await api.addServices(quote.id, serviceSelections, 'catalogue-selection-retry-001');
      assert.equal(retriedQuote.lines.length, updatedQuote.lines.length);
      assert.equal(updatedQuote.lines.length, 2);
      assert.ok(updatedQuote.workItems.length >= 3);
      assert.equal(updatedQuote.lines[0].serviceCode, 'REM-01');
      assert.equal(updatedQuote.lines[1].priceBasis, 'from');
      assert.ok(updatedQuote.notes.includes('Indicative pricing.'));
      assert.ok(updatedQuote.terms.includes('Indicative pricing.'));

      const invoice = await api.createDraft({ type: 'invoice', clientId: clients[0].id, reference: 'Catalogue invoice contract test' });
      invoiceId = invoice.id;
      await assert.rejects(() => api.addServices(invoice.id, [{ serviceId: custom.id, qty: 1 }]), (err: unknown) => {
        assert.ok(err instanceof ApiError);
        assert.equal(err.status, 409);
        assert.equal(err.code, 'SERVICE_NOT_QUOTABLE');
        return true;
      });

      const revisedPrice = (fixed.priceCents || 0) + 100;
      const { id: _fixedId, ...editable } = fixed;
      const revised = await api.updateService(fixed.id, { ...editable, priceCents: revisedPrice });
      assert.equal(revised.priceCents, revisedPrice);
      const history = await api.listServicePriceHistory(fixed.id);
      assert.ok(history.length >= 1);
      assert.equal(history[0].priceCents, revisedPrice);
      const archived = await api.setServiceActive(fixed.id, false);
      assert.equal(archived.active, false);
      assert.equal((await api.listServices()).some((service) => service.id === fixed.id), false);
      const restored = await api.setServiceActive(fixed.id, true);
      assert.equal(restored.active, true);
    } finally {
      if (quoteId) await api.archiveDraft(quoteId);
      if (invoiceId) await api.deleteDraft(invoiceId, true);
    }
  });

  test(`[${name}] Supplier, courier and rate-card administration`, async () => {
    const api = createClient();
    const supplierInput = {
      name: `${name} Procurement Supplier`, contactPerson: 'Accounts', phone: '0215550100',
      email: 'accounts@example.test', website: 'https://parts.example.test', accountNumber: 'ACC-TEST',
      vatNumber: '', address: 'Cape Town', paymentTermsDays: 30, leadTimeDays: 4, notes: '',
    };
    const supplier = await api.createSupplier(supplierInput);
    assert.equal((await api.listSuppliers()).some((item) => item.id === supplier.id), true);
    const updatedSupplier = await api.updateSupplier(supplier.id, { ...supplierInput, paymentTermsDays: 45 });
    assert.equal(updatedSupplier.paymentTermsDays, 45);
    await api.setSupplierArchived(supplier.id, true);
    assert.equal((await api.listSuppliers()).some((item) => item.id === supplier.id), false);
    assert.equal((await api.listSuppliers(true)).some((item) => item.id === supplier.id), true);
    await api.setSupplierArchived(supplier.id, false);

    const courier = await api.createCourier({
      name: `${name} Procurement Courier`, phone: '0215550101', email: 'dispatch@example.test',
      accountNumber: 'COURIER-TEST', trackingUrl: 'https://track.example.test/{waybill}', notes: '',
    });
    const rateInput = {
      name: 'Overnight', pricingModel: 'per_kg' as const, baseCents: 2500, perKgCents: 1200,
      perKmCents: 0, minimumCents: 2500, freeOverCents: 100000, fuelSurchargePercent: 8.5, zone: '', notes: '',
    };
    const service = await api.createCourierService(courier.id, rateInput);
    assert.equal(service.courierId, courier.id);
    const updatedService = await api.updateCourierService(service.id, { ...rateInput, perKgCents: 1300 });
    assert.equal(updatedService.perKgCents, 1300);
    await api.setCourierServiceArchived(service.id, true);
    const archivedCourier = (await api.listCouriers(true)).find((item) => item.id === courier.id);
    assert.equal(archivedCourier?.services.find((item) => item.id === service.id)?.archivedAt !== null, true);
    await api.setCourierServiceArchived(service.id, false);
    await api.setCourierArchived(courier.id, true);
    assert.equal((await api.listCouriers()).some((item) => item.id === courier.id), false);
    await api.setCourierArchived(courier.id, false);
    const restoredCourier = (await api.listCouriers()).find((item) => item.id === courier.id);
    assert.equal(restoredCourier?.services.length, 1);
  });

  test(`[${name}] Settings and Dashboard queries`, async () => {
    const api = createClient();
    const settings = await api.getSettings();
    assert.ok(settings.businessName);

    const dashboard = await api.getDashboard(2026);
    assert.equal(dashboard.year, 2026);
    assert.ok(dashboard.totals.invoicedCents >= 0);
    assert.ok(dashboard.monthly.length === 12);
    assert.ok(dashboard.nextNumbers.invoice);
    assert.ok(dashboard.nextNumbers.quotation);
    assert.ok(dashboard.nextNumbers.jobcard);
  });
}

// 1. Run against MockApi
runApiContractSuite('MockApi', () => {
  return new MockApi(rawSeedData as unknown as RawSeedData, '2026-11-08');
});

// 2. Run against HttpApi if VITE_API_URL or API_URL is set in environment
if (process.env.VITE_API_URL || process.env.API_URL) {
  const url = process.env.VITE_API_URL || process.env.API_URL;
  runApiContractSuite('HttpApi', () => new HttpApi(url, process.env.VITE_API_TOKEN || ''));
}
