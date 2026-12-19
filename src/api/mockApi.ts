import {
  ApiClient,
  CreateClientInput,
  CreateDraftInput,
  AddPaymentInput,
  DocumentFilters,
} from './client.ts';
import {
  Client,
  ClientDuplicateMatch,
  Doc,
  DocType,
  Settings,
  Storage,
  Capabilities,
  DashboardSummary,
  DocumentRevision,
  StockAllocationResult,
  StockReservation, StockReservationInput, StockReservationStatus, StockReservationConversionResult,
  StockSerial, StockSerialEventInput, StockSerialEventType, StockSerialStatus, StockWarrantyStatus,
  StockAllocation,
  StockAllocationReversalResult,
  StockAdjustmentInput,
  StockAdjustmentResult,
  StockAdjustment,
  StockIntakeInput,
  StockItem,
  ApiError,
  ISODate,
  ActionApproval,
  BackupStatus,
  DataImportResult,
  CatalogueService,
  ServiceCategory,
  ServiceSelection,
  ServiceUsage,
  UpdateCatalogueServiceInput,
  CreateCatalogueServiceInput,
  ServiceCategoryUpdateInput,
  ServicePriceHistory,
  Supplier,
  SupplierInput,
  Courier,
  CourierInput,
  CourierService,
  CourierServiceInput,
  Purchase,
  PurchaseInput,
  PurchaseUpdateInput,
  PurchaseLineInput,
  PurchaseStatus,
  PurchaseReceipt,
  PurchaseReceiptResult,
  ReceivePurchaseInput,
  PurchaseShipment,
  PurchaseShipmentInput,
  PurchaseShipmentParcel,
  PurchaseShipmentParcelInput,
  PurchaseShipmentStatus,
  SupplierInvoice,
  SupplierInvoiceInput,
  SupplierInvoiceReconciliation,
  SupplierInvoiceReconciliationInput,
  SupplierPaymentBatch,
  SupplierPaymentBatchInput,
  SupplierPaymentInput,
  SupplierPaymentReversalInput,
  SupplierPaymentReversal,
  SupplierCreditNoteInput,
  SupplierCreditNote,
  SupplierReturn, SupplierReturnInput, SupplierReturnStatus, SupplierReturnCreditInput,
  SupplierReturnDispatch, SupplierReturnDispatchInput, SupplierReturnDispatchStatus, SupplierReturnDispatchProof, SupplierReturnDispatchProofType,
  SupplierInvoiceDocument,
  SupplierPaymentProof,
  Contract,
  ContractDocument,
  ContractDocumentKind,
  ContractInput,
  ContractStatus,
  PaymentProof,
  PaymentReversal,
  PaymentReversalInput,
} from './types.ts';
import { loadSeed, RawSeedData } from './seedLoader.ts';
import rawCatalogue from '../../seed/service-catalogue.json';
import { loadCatalogue, RawCatalogue } from './catalogueLoader.ts';
import { applyServices } from '../domain/servicePicker.ts';
import { getTodayISO, addDays, calculateDaysOverdue, parseISODate } from '../domain/dates.ts';
import { calculateTotals, calculateLineNetTotal, calculateLineDiscountCents } from '../domain/totals.ts';
import { deriveInvoiceStatus, deriveQuotationStatus, convertQuotationToInvoice } from '../domain/status.ts';
import { paidSum } from '../domain/payments.ts';

export class MockApi implements ApiClient {
  private nextMockId = 0;
  private clients: Client[] = [];
  private readonly archivedClientIds = new Set<string>();
  private readonly clientCreationIdempotency = new Map<string, { fingerprint: string; clientId: string }>();
  private documents: Doc[] = [];
  private contracts: Contract[] = [];
  private readonly contractCreationIdempotency = new Map<string, { fingerprint: string; contractId: string }>();
  private readonly contractDocumentFiles = new Map<string, Blob>();
  private readonly paymentProofFiles = new Map<string, Blob>();
  private stockItems: StockItem[] = [];
  private stockSerials: StockSerial[] = [];
  private readonly stockReturnSerials = new Map<string,string[]>();
  private readonly stockSerialEventIdempotency = new Map<string,{fingerprint:string;serialId:string}>();
  private readonly supplierIds = new Map<string, string>();
  private suppliers: Supplier[] = [];
  private couriers: Courier[] = [];
  private purchases: Purchase[] = [];
  private readonly purchaseReceipts = new Map<string, PurchaseReceipt[]>();
  private readonly purchaseShipments = new Map<string, PurchaseShipment[]>();
  private readonly purchaseIdempotency = new Map<string, { fingerprint: string; purchaseId: string }>();
  private readonly purchaseLineIdempotency = new Map<string, { fingerprint: string; purchaseId: string; lineId: string }>();
  private readonly receiptIdempotency = new Map<string, { fingerprint: string; result: PurchaseReceiptResult }>();
  private readonly shipmentIdempotency = new Map<string, { fingerprint: string; shipmentId: string }>();
  private readonly shipmentParcelIdempotency = new Map<string, { fingerprint: string; shipmentId: string; parcelId: string }>();
  private supplierInvoices: SupplierInvoice[] = [];
  private readonly supplierInvoiceReconciliations = new Map<string, SupplierInvoiceReconciliation>();
  private supplierPaymentBatches: SupplierPaymentBatch[] = [];
  private readonly supplierPaymentBatchIdempotency = new Map<string, { fingerprint: string; batchId: string }>();
  private supplierInvoiceDocuments: SupplierInvoiceDocument[] = [];
  private supplierPaymentProofs: SupplierPaymentProof[] = [];
  private readonly supplierAttachmentFiles = new Map<string, Blob>();
  private readonly supplierInvoiceIdempotency = new Map<string, { fingerprint: string; invoiceId: string }>();
  private readonly supplierPaymentIdempotency = new Map<string, { fingerprint: string; invoiceId: string }>();
  private readonly supplierPaymentReversalIdempotency = new Map<string, { fingerprint: string; invoiceId: string }>();
  private readonly supplierCreditNoteIdempotency = new Map<string, { fingerprint: string; invoiceId: string }>();
  private supplierReturns: SupplierReturn[] = [];
  private readonly supplierReturnIdempotency = new Map<string, { fingerprint: string; returnId: string }>();
  private supplierReturnDispatches:SupplierReturnDispatch[]=[];
  private readonly supplierReturnDispatchIdempotency=new Map<string,{fingerprint:string;dispatchId:string}>();
  private readonly supplierReturnDispatchProofFiles=new Map<string,Blob>();
  private stockAllocations: StockAllocation[] = [];
  private readonly stockReversalIdempotency = new Map<string, { fingerprint: string; result: StockAllocationReversalResult }>();
  private readonly stockAdjustmentIdempotency = new Map<string, { fingerprint: string; result: StockAdjustmentResult }>();
  private stockAdjustments: StockAdjustment[] = [];
  private stockReservations: StockReservation[] = [];
  private readonly stockReservationIdempotency = new Map<string, { fingerprint: string; reservationId: string }>();
  private readonly stockReservationConversionKeys = new Map<string,string>();
  private readonly serviceCatalogue = loadCatalogue(rawCatalogue as unknown as RawCatalogue);
  private readonly services: CatalogueService[] = this.serviceCatalogue.services;
  private readonly serviceCategories: ServiceCategory[] = this.serviceCatalogue.categories;
  private readonly servicePriceHistory = new Map<string, ServicePriceHistory[]>();
  private readonly stockInvoiceIds = new Map<string, string>();
  private readonly allocatedCourierCents = new Map<string, number>();
  private quotationRevisions: DocumentRevision[] = [];
  private readonly quotationRevisionIdempotency = new Map<string, { fingerprint: string; documentId: string; result: Doc }>();
  private readonly documentCreationIdempotency = new Map<string, { fingerprint: string; documentId: string }>();
  private readonly documentServiceAdditionIdempotency = new Map<string, { fingerprint: string; documentId: string }>();
  private readonly paymentIdempotency = new Map<string, { documentId: string; fingerprint: string }>();
  private readonly paymentReversalIdempotency = new Map<string,{documentId:string;paymentId:string;fingerprint:string}>();
  private readonly stockIntakeIdempotency = new Map<string, { intakeId: string; fingerprint: string }>();
  private readonly stockAllocationIdempotency = new Map<string, { itemId: string; documentId: string; quantity: number; allocationId: string; fingerprint: string }>();
  private settings: Settings;
  private storage: Storage;
  private capabilities: Capabilities;
  private today: ISODate;
  private backupStatus: BackupStatus = { enabled: false, running: false, retainedCount: 0 };

  constructor(seedRaw?: RawSeedData, today: ISODate = getTodayISO()) {
    this.today = today;
    if (seedRaw) {
      const loaded = loadSeed(seedRaw, today);
      this.clients = loaded.clients;
      this.documents = loaded.documents;
      this.settings = loaded.settings;
      this.storage = loaded.storage;
      this.capabilities = loaded.capabilities;
    } else {
      this.settings = {
        businessName: 'Example IT Repairs',
        person: 'Alex Morgan',
        phone: '000 000 0000',
        email: 'info@example.co.za',
        location: 'Cape Town, South Africa',
        bankName: 'Example Bank',
        accountHolder: 'Example IT Repairs',
        accountNumber: '0000000000',
        branchCode: '000000',
        taxRate: 0,
        defaultTermsDays: 7,
        quoteValidityDays: 14,
        backupEnabled: false,
        backupDirectory: '',
        backupIntervalDays: 1,
        backupRetentionCount: 14,
      };
      this.storage = {
        dataDir: '%APPDATA%\\JobCard',
        dbPath: '%APPDATA%\\JobCard\\jobcard.sqlite',
        clientsDir: '%APPDATA%\\JobCard\\Clients',
        templatesDir: '%APPDATA%\\JobCard\\Templates',
      };
      this.capabilities = {
        docx: true,
        pdf: true,
        revealInFolder: true,
      };
    }
  }

  async listContracts(filters: { status?: ContractStatus; clientId?: string } = {}): Promise<Contract[]> {
    return JSON.parse(JSON.stringify(this.contracts.filter((item) =>
      (!filters.status || item.status === filters.status) && (!filters.clientId || item.clientId === filters.clientId)
    ).sort((a, b) => b.startDate.localeCompare(a.startDate))));
  }

  async listContractDocuments(contractId: string): Promise<ContractDocument[]> {
    const contract = this.contracts.find((entry) => entry.id === contractId);
    if (!contract) throw new ApiError(404, 'NOT_FOUND', 'Contract not found');
    return JSON.parse(JSON.stringify(contract.documents));
  }

  async uploadContractDocument(contractId: string, file: File, kind: ContractDocumentKind): Promise<ContractDocument> {
    const contract = this.contracts.find((entry) => entry.id === contractId);
    if (!contract) throw new ApiError(404, 'NOT_FOUND', 'Contract not found');
    if (!file.size) throw new ApiError(400, 'EMPTY_FILE', 'Uploaded file is empty');
    if (file.size > 10 * 1024 * 1024) throw new ApiError(413, 'UPLOAD_TOO_LARGE', 'Upload exceeds the 10 MB file limit');
    const extension = file.name.toLowerCase().slice(file.name.lastIndexOf('.'));
    const mimeTypes: Record<string, string> = { '.pdf': 'application/pdf', '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.webp': 'image/webp' };
    const mimeType = mimeTypes[extension];
    if (!mimeType) throw new ApiError(415, 'UNSUPPORTED_MEDIA_TYPE', 'Only PDF, PNG, JPEG and WebP files are accepted');
    const id = 'mock-contract-document-' + Date.now() + '-' + this.nextMockId++;
    const document: ContractDocument = { id, contractId, kind, originalFilename: file.name, mimeType, sizeBytes: file.size, sha256: '0'.repeat(64), uploadedAt: new Date().toISOString() };
    contract.documents.push(document);
    this.contractDocumentFiles.set(id, new Blob([file], { type: mimeType }));
    return { ...document };
  }

  async getContractDocumentFile(id: string): Promise<Blob> {
    const file = this.contractDocumentFiles.get(id);
    if (!file) throw new ApiError(404, 'NOT_FOUND', 'Contract document not found');
    return file;
  }

  async getContract(id: string): Promise<Contract> {
    const item = this.contracts.find((entry) => entry.id === id);
    if (!item) throw new ApiError(404, 'NOT_FOUND', 'Contract not found');
    return JSON.parse(JSON.stringify(item));
  }

  async createContract(input: ContractInput): Promise<Contract> {
    const key = input.idempotencyKey ?? '';
    if (key && (key.trim() !== key || !/^[A-Za-z0-9._:-]{8,128}$/.test(key))) throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid idempotency key');
    const title = input.title.trim(), description = input.description.trim(), notes = input.notes.trim();
    const fingerprint = JSON.stringify({ ...input, idempotencyKey: undefined, title, description, notes });
    if (key) {
      const previous = this.contractCreationIdempotency.get(key);
      if (previous) {
        if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different contract request');
        const existing = this.contracts.find((entry) => entry.id === previous.contractId);
        if (!existing) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'The contract created by this Idempotency-Key no longer exists; use a new key for a new contract');
        return JSON.parse(JSON.stringify(existing));
      }
    }
    const client = this.clients.find((entry) => entry.id === input.clientId && !this.archivedClientIds.has(entry.id));
    if (!client) throw new ApiError(404, 'NOT_FOUND', 'Active client not found');
    if (!title || title.length > 160 || !/^\d{4}-\d{2}-\d{2}$/.test(input.startDate) || !Number.isSafeInteger(input.amountCents) || input.amountCents < 0) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid contract details');
    }
    if (input.endDate && (!/^\d{4}-\d{2}-\d{2}$/.test(input.endDate) || input.endDate < input.startDate)) throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid contract end date');
    if (!['weekly', 'monthly', 'quarterly', 'annual', 'once_off'].includes(input.billingCycle)) throw new ApiError(400, 'VALIDATION_FAILED', 'Unsupported billing cycle');
    if (input.billingCycle === 'once_off' && input.billingDay !== null) throw new ApiError(400, 'VALIDATION_FAILED', 'Once-off contracts do not have a billing day');
    if (input.billingDay !== null && (!Number.isInteger(input.billingDay) || input.billingDay < 1 || input.billingDay > 31)) throw new ApiError(400, 'VALIDATION_FAILED', 'Billing day must be between 1 and 31');
    if ((input.status || 'draft') !== 'draft' && input.status !== 'active') throw new ApiError(400, 'VALIDATION_FAILED', 'New contracts must start as draft or active');
    const now = new Date().toISOString();
    const created: Contract = { clientId: input.clientId, title, status: input.status || 'draft', startDate: input.startDate, endDate: input.endDate, billingCycle: input.billingCycle, billingDay: input.billingDay, amountCents: input.amountCents, id: 'mock-contract-' + Date.now() + '-' + this.nextMockId++, clientName: client.name, description, notes, createdAt: now, updatedAt: now, documents: [] };
    this.contracts.push(created);
    if (key) this.contractCreationIdempotency.set(key, { fingerprint, contractId: created.id });
    return JSON.parse(JSON.stringify(created));
  }

  async updateContract(id: string, input: ContractInput): Promise<Contract> {
    const current = this.contracts.find((entry) => entry.id === id);
    if (!current) throw new ApiError(404, 'NOT_FOUND', 'Contract not found');
    if (current.status === 'ended' || current.status === 'cancelled') throw new ApiError(409, 'CONTRACT_TERMINAL', 'Ended or cancelled contracts cannot be edited');
    if (current.clientId !== input.clientId) throw new ApiError(409, 'CONTRACT_CLIENT_IMMUTABLE', 'A contract cannot be moved to another client');
    const replacement = await this.createValidatedUpdate(current, input);
    Object.assign(current, replacement, { updatedAt: new Date().toISOString() });
    return JSON.parse(JSON.stringify(current));
  }

  private async createValidatedUpdate(current: Contract, input: ContractInput): Promise<Partial<Contract>> {
    const title = input.title.trim();
    if (!title || title.length > 160 || !/^\d{4}-\d{2}-\d{2}$/.test(input.startDate) || !Number.isSafeInteger(input.amountCents) || input.amountCents < 0) throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid contract details');
    if (input.endDate && (!/^\d{4}-\d{2}-\d{2}$/.test(input.endDate) || input.endDate < input.startDate)) throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid contract end date');
    if (!['weekly', 'monthly', 'quarterly', 'annual', 'once_off'].includes(input.billingCycle)) throw new ApiError(400, 'VALIDATION_FAILED', 'Unsupported billing cycle');
    if (input.billingCycle === 'once_off' && input.billingDay !== null) throw new ApiError(400, 'VALIDATION_FAILED', 'Once-off contracts do not have a billing day');
    if (input.billingDay !== null && (!Number.isInteger(input.billingDay) || input.billingDay < 1 || input.billingDay > 31)) throw new ApiError(400, 'VALIDATION_FAILED', 'Billing day must be between 1 and 31');
    return { title, startDate: input.startDate, endDate: input.endDate, billingCycle: input.billingCycle, billingDay: input.billingDay, amountCents: input.amountCents, description: input.description.trim(), notes: input.notes.trim() };
  }

  async setContractStatus(id: string, status: ContractStatus): Promise<Contract> {
    const current = this.contracts.find((entry) => entry.id === id);
    if (!current) throw new ApiError(404, 'NOT_FOUND', 'Contract not found');
    const allowed: Record<ContractStatus, ContractStatus[]> = { draft: ['active', 'cancelled'], active: ['paused', 'ended', 'cancelled'], paused: ['active', 'ended', 'cancelled'], ended: [], cancelled: [] };
    if (current.status !== status && !allowed[current.status].includes(status)) throw new ApiError(409, 'INVALID_CONTRACT_TRANSITION', 'Invalid contract status transition');
    current.status = status; current.updatedAt = new Date().toISOString();
    return JSON.parse(JSON.stringify(current));
  }
  // --- Clients ---
  async listClients(): Promise<Client[]> {
    return this.clients
      .filter((client) => !this.archivedClientIds.has(client.id))
      .sort((a, b) => a.name.localeCompare(b.name));
  }


  async listStockReservations(): Promise<StockReservation[]> {
    const now=Date.now();
    for(const reservation of this.stockReservations){
      if(reservation.status==='reserved'&&reservation.expiresAt&&Date.parse(reservation.expiresAt)<=now){
        reservation.status='expired';reservation.updatedAt=new Date().toISOString();
        const item=this.stockItems.find(row=>row.id===reservation.stockItemId);
        if(item)item.quantityAvailable+=reservation.quantity;
        reservation.events.push({id:'mock-reservation-event-'+this.nextMockId++,fromStatus:'reserved',toStatus:'expired',note:'Reservation expiry reached',occurredAt:reservation.updatedAt});
      }
    }
    return JSON.parse(JSON.stringify(this.stockReservations));
  }

  async createStockReservation(input:StockReservationInput,idempotencyKey:string):Promise<StockReservation>{
    await this.listStockReservations();
    const key=idempotencyKey.trim();
    if(key!==idempotencyKey||!/^[A-Za-z0-9._:-]{8,128}$/.test(key))throw new ApiError(400,'VALIDATION_FAILED','A valid Idempotency-Key is required');
    const normalized={...input,stockItemId:input.stockItemId.trim(),clientId:input.clientId.trim(),jobCardId:input.jobCardId?.trim()||'',reason:input.reason.trim(),expiresAt:input.expiresAt||''};
    if(!normalized.stockItemId||!normalized.clientId||!Number.isInteger(normalized.quantity)||normalized.quantity<1||!normalized.reason||normalized.reason.length>300)throw new ApiError(400,'VALIDATION_FAILED','A stock item, client, positive quantity and reason are required');
    if(normalized.expiresAt&&(!Number.isFinite(Date.parse(normalized.expiresAt))||Date.parse(normalized.expiresAt)<=Date.now()))throw new ApiError(400,'VALIDATION_FAILED','Reservation expiry must be in the future');
    const fingerprint=JSON.stringify(normalized);
    const previous=this.stockReservationIdempotency.get(key);
    if(previous){if(previous.fingerprint!==fingerprint)throw new ApiError(409,'IDEMPOTENCY_KEY_REUSED','This Idempotency-Key was already used for a different reservation');const existing=this.stockReservations.find(row=>row.id===previous.reservationId);if(!existing)throw new ApiError(409,'IDEMPOTENCY_TARGET_DELETED','Original reservation no longer exists');return JSON.parse(JSON.stringify(existing));}
    const item=this.stockItems.find(row=>row.id===normalized.stockItemId);
    const client=this.clients.find(row=>row.id===normalized.clientId&&!this.archivedClientIds.has(row.id));
    if(!item)throw new ApiError(404,'NOT_FOUND','Stock item not found');
    if(!client)throw new ApiError(404,'NOT_FOUND','Active client not found');
    if(normalized.quantity>item.quantityAvailable)throw new ApiError(409,'INSUFFICIENT_AVAILABLE_STOCK','Reservation quantity exceeds available stock');
    if(normalized.jobCardId){const job=this.documents.find(row=>row.id===normalized.jobCardId&&row.type==='jobcard'&&row.clientId===client.id);if(!job)throw new ApiError(400,'VALIDATION_FAILED','Job card must belong to the selected client');}
    const now=new Date().toISOString();
    const value:StockReservation={id:'mock-stock-reservation-'+this.nextMockId++,stockItemId:item.id,itemDescription:item.description,clientId:client.id,clientName:client.name,jobCardId:normalized.jobCardId||null,jobCardNumber:normalized.jobCardId?this.documents.find(row=>row.id===normalized.jobCardId)?.number||null:null,quantity:normalized.quantity,reason:normalized.reason,expiresAt:normalized.expiresAt||null,status:'reserved',allocationId:null,createdAt:now,updatedAt:now,events:[{id:'mock-reservation-event-'+this.nextMockId++,fromStatus:null,toStatus:'reserved',note:'Reserved for '+normalized.reason,occurredAt:now}]};
    item.quantityAvailable-=normalized.quantity;
    this.stockReservations.unshift(value);
    this.stockReservationIdempotency.set(key,{fingerprint,reservationId:value.id});
    return JSON.parse(JSON.stringify(value));
  }

  async setStockReservationStatus(id:string,status:StockReservationStatus,note:string):Promise<StockReservation>{
    await this.listStockReservations();
    const reservation=this.stockReservations.find(row=>row.id===id);
    if(!reservation)throw new ApiError(404,'NOT_FOUND','Stock reservation not found');
    if(status!=='released'||!note.trim()||note.trim().length>1000)throw new ApiError(400,'VALIDATION_FAILED','Only release with a note is available');
    if(reservation.status==='released'&&reservation.events.at(-1)?.note===note.trim())return JSON.parse(JSON.stringify(reservation));
    if(reservation.status!=='reserved')throw new ApiError(409,'RESERVATION_NOT_ACTIVE','Only an active reservation can be released');
    const item=this.stockItems.find(row=>row.id===reservation.stockItemId);
    if(item)item.quantityAvailable+=reservation.quantity;
    const previous=reservation.status;reservation.status='released';reservation.updatedAt=new Date().toISOString();
    reservation.events.push({id:'mock-reservation-event-'+this.nextMockId++,fromStatus:previous,toStatus:'released',note:note.trim(),occurredAt:reservation.updatedAt});
    return JSON.parse(JSON.stringify(reservation));
  }

  async convertStockReservation(id:string,idempotencyKey:string):Promise<StockReservationConversionResult>{
    await this.listStockReservations();
    const reservation=this.stockReservations.find(row=>row.id===id);
    if(!reservation)throw new ApiError(404,'NOT_FOUND','Stock reservation not found');
    if(reservation.status==='converted'){
      if(this.stockReservationConversionKeys.get(id)!==idempotencyKey)throw new ApiError(409,'RESERVATION_NOT_ACTIVE','Reservation was already converted with a different idempotency key');
      const allocation=await this.allocateStock(reservation.stockItemId,reservation.clientId,reservation.quantity,idempotencyKey);
      return {reservation:JSON.parse(JSON.stringify(reservation)),allocation};
    }
    if(reservation.status!=='reserved')throw new ApiError(409,'RESERVATION_NOT_ACTIVE','Only an active reservation can be converted');
    const item=this.stockItems.find(row=>row.id===reservation.stockItemId);
    if(!item)throw new ApiError(404,'NOT_FOUND','Stock item not found');
    item.quantityAvailable+=reservation.quantity;
    let allocation:StockAllocationResult;
    try{allocation=await this.allocateStock(reservation.stockItemId,reservation.clientId,reservation.quantity,idempotencyKey);}
    catch(error){item.quantityAvailable-=reservation.quantity;throw error;}
    const matched=this.stockAllocations.filter(row=>row.itemId===reservation.stockItemId&&row.clientId===reservation.clientId&&row.quantity===reservation.quantity).sort((a,b)=>b.createdAt.localeCompare(a.createdAt))[0];
    const previous=reservation.status;reservation.status='converted';reservation.allocationId=matched?.id||null;this.stockReservationConversionKeys.set(id,idempotencyKey);reservation.updatedAt=new Date().toISOString();
    reservation.events.push({id:'mock-reservation-event-'+this.nextMockId++,fromStatus:previous,toStatus:'converted',note:'Converted to stock allocation',occurredAt:reservation.updatedAt});
    return {reservation:JSON.parse(JSON.stringify(reservation)),allocation};
  }

  async listStockItems(): Promise<StockItem[]> {
    await this.listStockReservations();
    return JSON.parse(JSON.stringify(this.stockItems));
  }

  async listStockSerials():Promise<StockSerial[]>{
    return JSON.parse(JSON.stringify(this.stockSerials));
  }

  async recordStockSerialEvent(id:string,input:StockSerialEventInput,idempotencyKey:string):Promise<StockSerial>{
    const key=idempotencyKey.trim();
    if(!key||key!==idempotencyKey||!/^[A-Za-z0-9._:-]{8,128}$/.test(key)||!input.note.trim()||input.note.trim().length>1000)throw new ApiError(400,'VALIDATION_FAILED','A valid idempotency key and event note are required');
    const normalized={serialId:id,eventType:input.eventType,note:input.note.trim(),relatedSerialId:input.relatedSerialId||''};
    const fingerprint=JSON.stringify(normalized);
    const previous=this.stockSerialEventIdempotency.get(key);
    if(previous){if(previous.fingerprint!==fingerprint)throw new ApiError(409,'IDEMPOTENCY_KEY_REUSED','This key was used for a different serial event');const existing=this.stockSerials.find((serial)=>serial.id===previous.serialId);if(!existing)throw new ApiError(409,'IDEMPOTENCY_TARGET_DELETED','Original serial no longer exists');return JSON.parse(JSON.stringify(existing));}
    const serial=this.stockSerials.find((entry)=>entry.id===id);
    if(!serial)throw new ApiError(404,'NOT_FOUND','Stock serial not found');
    const current=serial.warrantyStatus;
    let next:StockWarrantyStatus=current;
    switch(input.eventType){
      case 'warranty_claim_opened':if(current!=='none'&&current!=='repaired')throw new ApiError(409,'INVALID_WARRANTY_TRANSITION','A warranty claim can only be opened from none or repaired');next='open';break;
      case 'repair_sent':if(current!=='open'&&current!=='failed')throw new ApiError(409,'INVALID_WARRANTY_TRANSITION','Only an open or failed warranty case can be sent for repair');next='in_repair';break;
      case 'repair_returned':if(current!=='in_repair')throw new ApiError(409,'INVALID_WARRANTY_TRANSITION','Serial is not currently in repair');next='repaired';break;
      case 'replacement_received':if(!['open','failed','in_repair'].includes(current))throw new ApiError(409,'INVALID_WARRANTY_TRANSITION','Replacement requires an open warranty or repair case');next='replaced';break;
      case 'failed':if(current!=='open'&&current!=='in_repair')throw new ApiError(409,'INVALID_WARRANTY_TRANSITION','Serial can only be marked failed from an open warranty or repair case');next='failed';break;
      case 'warranty_closed':if(!['open','repaired','replaced','failed'].includes(current))throw new ApiError(409,'INVALID_WARRANTY_TRANSITION','Warranty case cannot be closed from its current state');next='closed';break;
      case 'note':break;
      default:throw new ApiError(400,'VALIDATION_FAILED','Unsupported serial event type');
    }
    const now=new Date().toISOString();
    const event:StockSerial['events'][number]={id:'mock-serial-event-'+this.nextMockId++,eventType:input.eventType,fromStatus:serial.status,toStatus:serial.status,fromWarrantyStatus:current,toWarrantyStatus:next,note:input.note.trim(),relatedSerialId:input.relatedSerialId||null,occurredAt:now};
    const item=this.stockItems.find((row)=>row.id===serial.stockItemId);
    const blocked=(value:StockWarrantyStatus)=>['open','in_repair','failed','replaced'].includes(value);
    if(item&&serial.status==='available'&&!blocked(current)&&blocked(next))item.quantityAvailable=Math.max(0,item.quantityAvailable-1);
    if(item&&serial.status==='available'&&blocked(current)&&!blocked(next))item.quantityAvailable+=1;
    serial.warrantyStatus=next;serial.updatedAt=now;serial.events.push(event);
    this.stockSerialEventIdempotency.set(key,{fingerprint,serialId:id});
    return JSON.parse(JSON.stringify(serial));
  }

  async adjustStock(itemId: string, input: StockAdjustmentInput): Promise<StockAdjustmentResult> {
    await this.listStockReservations();
    const reason = input.reason.trim();
    const fingerprint = JSON.stringify({ itemId, kind: input.kind, quantityDelta: input.quantityDelta, reason });
    const previous = this.stockAdjustmentIdempotency.get(input.idempotencyKey);
    if (previous) {
      if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different stock adjustment');
      return JSON.parse(JSON.stringify(previous.result));
    }
    const item = this.stockItems.find((entry) => entry.id === itemId);
    if (!item) throw new ApiError(404, 'NOT_FOUND', 'Stock item not found');
    if(item.serialTrackingEnabled)throw new ApiError(409,'SERIAL_TRACKED_ADJUSTMENT_REQUIRED','Serialized stock must be changed through its serial lifecycle');
    if (!['damaged', 'lost', 'internal_use', 'stock_count'].includes(input.kind) || !Number.isInteger(input.quantityDelta) || input.quantityDelta === 0 || (input.kind !== 'stock_count' && input.quantityDelta > 0)) throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid stock adjustment quantity or type');
    if (!reason || reason.length > 300 || !input.idempotencyKey) throw new ApiError(400, 'VALIDATION_FAILED', 'A reason and idempotency key are required');
    const after = item.quantityReceived + input.quantityDelta;
    const allocated = this.stockAllocations.filter((entry) => entry.itemId === itemId && !entry.reversedAt).reduce((sum, entry) => sum + entry.quantity, 0);
    const reservedCustomers=this.stockReservations.filter((entry)=>entry.stockItemId===itemId&&entry.status==='reserved').reduce((sum,entry)=>sum+entry.quantity,0);
    const reservedReturns=this.supplierReturns.filter((entry)=>entry.stockItemId===itemId&&['requested','approved'].includes(entry.status)).reduce((sum,entry)=>sum+entry.quantity,0);
    if (after < allocated+reservedCustomers+reservedReturns) throw new ApiError(409, 'STOCK_RESERVED', 'The adjustment cannot reduce on-hand stock below quantities already allocated or reserved');
    if (after < 0) throw new ApiError(409, 'INSUFFICIENT_STOCK', 'The adjustment would make on-hand stock negative');
    const adjustment = { id: 'stock-adjustment-' + (++this.nextMockId), stockItemId: itemId, kind: input.kind, quantityDelta: input.quantityDelta, quantityBefore: item.quantityReceived, quantityAfter: after, reason, createdAt: new Date().toISOString() };
    item.quantityReceived = after;
    item.quantityAvailable = after - allocated - reservedCustomers - reservedReturns;
    this.stockAdjustments.unshift(adjustment);
    const result: StockAdjustmentResult = { adjustment, item: JSON.parse(JSON.stringify(item)) };
    this.stockAdjustmentIdempotency.set(input.idempotencyKey, { fingerprint, result: JSON.parse(JSON.stringify(result)) });
    return JSON.parse(JSON.stringify(result));
  }

  async listStockAdjustments(): Promise<StockAdjustment[]> {
    return JSON.parse(JSON.stringify(this.stockAdjustments));
  }

  async listStockAllocations(): Promise<StockAllocation[]> {
    return JSON.parse(JSON.stringify(this.stockAllocations));
  }

  async reverseStockAllocation(allocationId: string, reason: string, idempotencyKey: string): Promise<StockAllocationReversalResult> {
    const fingerprint = JSON.stringify({ allocationId, reason: reason.trim() });
    const previous = this.stockReversalIdempotency.get(idempotencyKey);
    if (previous) {
      if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different stock reversal');
      return JSON.parse(JSON.stringify(previous.result));
    }
    const allocation = this.stockAllocations.find((entry) => entry.id === allocationId);
    if (!allocation) throw new ApiError(404, 'NOT_FOUND', 'Stock allocation not found');
    if (allocation.reversedAt) throw new ApiError(409, 'ALLOCATION_ALREADY_REVERSED', 'This stock allocation has already been reversed');
    if (!reason.trim() || reason.trim().length > 300) throw new ApiError(400, 'VALIDATION_FAILED', 'A reversal reason of 1-300 characters is required');
    const item = this.stockItems.find((entry) => entry.id === allocation.itemId);
    const document = this.documents.find((entry) => entry.id === allocation.invoiceId);
    if (!item || !document) throw new ApiError(409, 'ALLOCATION_RESULT_UNAVAILABLE', 'The linked stock or invoice is unavailable');
    if (document.number || document.archivedAt || document.status !== 'draft' || document.payments.length) throw new ApiError(409, 'STOCK_REVERSAL_REQUIRES_DRAFT', 'Stock can only be reversed while its linked invoice remains an unpaid, unissued draft');
    const expected = mockStockLines(item, allocation.quantity, allocation.courierCostCents);
    const nextLines = document.lines.map((line) => ({ ...line }));
    for (const wanted of expected) {
      let remaining = wanted.qty;
      for (let i = 0; i < nextLines.length && remaining > 0; i++) {
        const line = nextLines[i];
        if (line.description !== wanted.description || line.unitPriceCents !== wanted.unitPriceCents) continue;
        const take = Math.min(line.qty, remaining);
        line.qty -= take; line.discountCents=calculateLineDiscountCents(line.qty,line.unitPriceCents,line.discountBasisPoints||0);line.totalCents=calculateLineNetTotal(line.qty,line.unitPriceCents,line.discountBasisPoints||0);remaining -= take;
        if (line.qty === 0) { nextLines.splice(i, 1); i--; }
      }
      if (remaining > 0) throw new ApiError(409, 'STOCK_LINES_CHANGED', 'The linked draft invoice no longer contains the exact stock charges; no reversal was made');
    }
    document.lines = nextLines;
    const totals = calculateTotals(document.lines, this.settings.taxRate, document.payments,document.documentDiscountBasisPoints||0);
    document.subtotalCents=totals.subtotalCents;document.taxCents=totals.taxCents;document.totalCents=totals.totalCents;document.documentDiscountCents=totals.documentDiscountCents;document.discountCents=totals.discountCents;
    const reversedAt=new Date().toISOString();
    const releasedSerials=this.stockSerials.filter((entry)=>entry.allocationId===allocationId&&entry.status==='allocated');
    const usableReleased=releasedSerials.filter((serial)=>!['open','in_repair','failed','replaced'].includes(serial.warrantyStatus)).length;
    item.quantityAvailable += item.serialTrackingEnabled ? usableReleased : allocation.quantity;
    for(const serial of releasedSerials){const previous=serial.status;serial.status='available';serial.allocationId=null;serial.updatedAt=reversedAt;serial.events.push({id:'mock-serial-event-'+this.nextMockId++,eventType:'allocation_reversed',fromStatus:previous,toStatus:'available',fromWarrantyStatus:serial.warrantyStatus,toWarrantyStatus:serial.warrantyStatus,note:'Stock allocation reversed',relatedSerialId:null,occurredAt:reversedAt});}
    this.allocatedCourierCents.set(item.id, Math.max(0, (this.allocatedCourierCents.get(item.id) || 0) - allocation.courierCostCents));
    allocation.reversedAt = new Date().toISOString();
    const result: StockAllocationReversalResult = { allocationId, item, document, reversedAt: allocation.reversedAt };
    this.stockReversalIdempotency.set(idempotencyKey, { fingerprint, result: JSON.parse(JSON.stringify(result)) });
    return JSON.parse(JSON.stringify(result));
  }

  async createStockIntake(input: StockIntakeInput): Promise<StockItem[]> {
    let supplier = input.supplier.trim();
    if (input.source !== 'purchase' && input.source !== 'on_hand') {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Source must be purchase or on_hand');
    }
    if (input.source === 'purchase' && !supplier && !input.supplierId) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Supplier is required for purchased stock');
    }
    const allocationBasis = input.courierAllocationBasis || 'value';
    if (!['value', 'quantity', 'weight', 'equal'].includes(allocationBasis)) throw new ApiError(400, 'VALIDATION_FAILED', 'Choose value, quantity, weight or equal freight allocation');
    if (!Number.isSafeInteger(input.courierCostCents) || input.courierCostCents < 0 ||
      (input.source === 'on_hand' && (input.couriered || input.courierCostCents !== 0 || Boolean(input.supplierId) || allocationBasis !== 'value')) ||
      (!input.couriered && input.courierCostCents !== 0)) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Courier details are invalid for this stock intake');
    }
    if (input.items.length === 0) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'At least one stock item is required');
    }

    const valueWeights = input.items.map((line) => {
      const description = line.description.trim();
      const valid = description.length > 0 && Number.isInteger(line.quantity) && line.quantity > 0 &&
        line.quantity <= 1_000_000 && Number.isSafeInteger(line.unitCostCents) && line.unitCostCents > 0 &&
        Number.isSafeInteger(line.unitCostCents * line.quantity) &&
        Number.isInteger(line.weightGrams ?? 0) && (line.weightGrams ?? 0) >= 0 && (line.weightGrams ?? 0) <= 1_000_000_000 &&
        Number.isInteger(line.markupPercent) && line.markupPercent >= 8 && line.markupPercent <= 10;
      if (!valid) {
        throw new ApiError(400, 'VALIDATION_FAILED', 'Stock items require a description, positive quantity and cost, and 8GÃƒÆ’Ã‚Â¯Ãƒâ€šÃ‚Â¿Ãƒâ€šÃ‚Â½ÃƒÆ’Ã‚Â¯Ãƒâ€šÃ‚Â¿Ãƒâ€šÃ‚Â½10% markup');
      }
      return line.unitCostCents * line.quantity;
    });
    const seenSerials=new Set(this.stockSerials.map((serial)=>serial.serialNumber.toLowerCase()));
    const normalizedItems = input.items.map((line) => {
      const serialNumbers=(line.serialNumbers||[]).map((serial)=>serial.trim());
      if(serialNumbers.some((serial)=>!serial||serial.length>160)|| (serialNumbers.length>0&&serialNumbers.length!==line.quantity) || !Number.isInteger(line.warrantyMonths??0) || (line.warrantyMonths??0)<0 || (line.warrantyMonths??0)>120 || (line.warrantyTerms||'').trim().length>300 || (serialNumbers.length===0&&((line.warrantyMonths??0)>0||(line.warrantyTerms||'').trim()))) throw new ApiError(400,'VALIDATION_FAILED','Serial tracking requires one unique serial per unit and valid optional warranty details');
      for(const serial of serialNumbers){const key=serial.toLowerCase();if(seenSerials.has(key))throw new ApiError(409,'SERIAL_ALREADY_EXISTS','Serial numbers must be globally unique');seenSerials.add(key);}
      return {...line,description:line.description.trim(),weightGrams:line.weightGrams??0,serialNumbers,warrantyMonths:line.warrantyMonths??0,warrantyTerms:(line.warrantyTerms||'').trim()};
    });
    const allocationWeights = normalizedItems.map((line) => {
      if (allocationBasis === 'quantity') return line.quantity;
      if (allocationBasis === 'equal') return 1;
      if (allocationBasis === 'weight') {
        if (line.weightGrams <= 0) throw new ApiError(422, 'VALIDATION_FAILED', 'Weight-based freight allocation requires a positive weight in grams for every item');
        return line.weightGrams * line.quantity;
      }
      return line.unitCostCents * line.quantity;
    });
    const totalWeight = allocationWeights.reduce((sum, weight) => sum + weight, 0);
    if (!Number.isSafeInteger(totalWeight) || totalWeight <= 0 || !Number.isSafeInteger(valueWeights.reduce((sum, weight) => sum + weight, 0))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Stock intake value is outside the supported range');
    }

    let supplierId = '';
    if (input.source === 'purchase') {
      const selected = input.supplierId
        ? this.suppliers.find((item) => item.id === input.supplierId)
        : this.suppliers.find((item) => item.name.toLowerCase() === supplier.toLowerCase());
      if (input.supplierId && !selected) throw new ApiError(404, 'NOT_FOUND', 'Selected supplier was not found');
      if (selected?.archivedAt) throw new ApiError(409, 'SUPPLIER_ARCHIVED', 'Restore the supplier before recording a purchase');
      if (selected && supplier && selected.name.toLowerCase() !== supplier.toLowerCase()) {
        throw new ApiError(400, 'VALIDATION_FAILED', 'Supplier name does not match the selected supplier');
      }
      if (selected) supplier = selected.name;
      const supplierKey = supplier.toLocaleLowerCase();
      supplierId = selected?.id || input.supplierId || this.supplierIds.get(supplierKey) || `mock-supplier-${supplierKey.replace(/[^a-z0-9]+/g, '-')}`;
    }
    const normalizedSupplier = supplier;
    const supplierKey = normalizedSupplier.toLocaleLowerCase();
    const fingerprint = JSON.stringify({
      source: input.source,
      supplier: normalizedSupplier,
      supplierId,
      couriered: input.couriered,
      courierCostCents: input.courierCostCents,
      courierAllocationBasis: allocationBasis,
      items: normalizedItems,
    });
    const rawIdempotencyKey = input.idempotencyKey || '';
    const idempotencyKey = rawIdempotencyKey.trim();
    if (rawIdempotencyKey && (rawIdempotencyKey !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(idempotencyKey))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid stock intake idempotency key');
    }
    if (idempotencyKey) {
      const previous = this.stockIntakeIdempotency.get(idempotencyKey);
      if (previous) {
        if (previous.fingerprint !== fingerprint) {
          throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different stock intake');
        }
        return JSON.parse(JSON.stringify(this.stockItems.filter((item) => item.intakeId === previous.intakeId)));
      }
    }

    const courierShares = allocationWeights.map(() => 0);
    if (input.courierCostCents > 0) {
      const total = BigInt(totalWeight);
      const remainders: { index: number; remainder: bigint }[] = [];
      let allocated = 0;
      allocationWeights.forEach((weight, index) => {
        const product = BigInt(input.courierCostCents) * BigInt(weight);
        const share = product / total;
        courierShares[index] = Number(share);
        allocated += courierShares[index];
        remainders.push({ index, remainder: product % total });
      });
      remainders.sort((a, b) => a.remainder === b.remainder ? a.index - b.index : a.remainder > b.remainder ? -1 : 1);
      for (let index = 0; allocated < input.courierCostCents; index++, allocated++) {
        courierShares[remainders[index].index]++;
      }
    }

    if (input.source === 'purchase') {
      this.supplierIds.set(supplierKey, supplierId);
      if (!this.suppliers.some((item) => item.id === supplierId)) {
        const supplierNow = new Date().toISOString();
        this.suppliers.push({
          id: supplierId, name: normalizedSupplier, contactPerson: '', phone: '', email: '', website: '',
          accountNumber: '', vatNumber: '', address: '', paymentTermsDays: 0, leadTimeDays: 0, notes: '',
          archivedAt: null, createdAt: supplierNow, updatedAt: supplierNow,
        });
      }
    }
    const intakeId = `stock-intake-${Date.now()}-${Math.floor(Math.random() * 1000)}`;
    const createdAt = new Date().toISOString();
    const created = normalizedItems.map((line, index): StockItem => ({
      id: `stock-item-${Date.now()}-${index}-${Math.floor(Math.random() * 1000)}`,
      intakeId,
      source: input.source,
      supplier,
      supplierId,
      couriered: input.couriered,
      courierCostCents: input.courierCostCents,
      courierAllocationBasis: allocationBasis,
      description: line.description.trim(),
      weightGrams: line.weightGrams,
      quantityReceived: line.quantity,
      quantityAvailable: line.quantity,
      unitCostCents: line.unitCostCents,
      markupPercent: line.markupPercent,
      courierAllocatedCents: courierShares[index],
      createdAt,
      serialTrackingEnabled: (line.serialNumbers?.length||0)>0,
    }));
    this.stockItems.push(...created);
    normalizedItems.forEach((line,index)=>{
      if(!line.serialNumbers?.length)return;
      let warrantyEnd:string|null=null;
      if((line.warrantyMonths||0)>0){const expiry=new Date(createdAt);expiry.setUTCMonth(expiry.getUTCMonth()+line.warrantyMonths);warrantyEnd=expiry.toISOString();}
      for(const serialNumber of line.serialNumbers){
        const serialId='mock-stock-serial-'+this.nextMockId++;
        const serial:StockSerial={id:serialId,stockItemId:created[index].id,itemDescription:created[index].description,serialNumber,status:'available',allocationId:null,warrantyStart:createdAt,warrantyEnd,warrantyTerms:line.warrantyTerms||'',warrantyStatus:'none',createdAt,updatedAt:createdAt,events:[{id:'mock-serial-event-'+this.nextMockId++,eventType:'received',fromStatus:null,toStatus:'available',fromWarrantyStatus:null,toWarrantyStatus:'none',note:'Serial captured on stock intake',relatedSerialId:null,occurredAt:createdAt}]};
        this.stockSerials.push(serial);
      }
    });
    if (idempotencyKey) {
      this.stockIntakeIdempotency.set(idempotencyKey, { intakeId, fingerprint });
    }
    return JSON.parse(JSON.stringify(created));
  }

  async allocateStock(itemId: string, clientId: string, quantity: number, rawIdempotencyKey = ''): Promise<StockAllocationResult> {
    const idempotencyKey = rawIdempotencyKey.trim();
    if (rawIdempotencyKey && (rawIdempotencyKey !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(idempotencyKey))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid stock allocation idempotency key');
    }
    const fingerprint = JSON.stringify({ itemId, clientId, quantity });
    if (idempotencyKey) {
      const previous = this.stockAllocationIdempotency.get(idempotencyKey);
      if (previous) {
        if (previous.fingerprint !== fingerprint) {
          throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different stock allocation');
        }
        const item = this.stockItems.find((stockItem) => stockItem.id === previous.itemId);
        const document = this.documents.find((doc) => doc.id === previous.documentId);
        if (!item || !document) {
          throw new ApiError(409, 'ALLOCATION_RESULT_UNAVAILABLE', 'The original stock allocation is no longer available');
        }
        return JSON.parse(JSON.stringify({ allocationId: previous.allocationId, item, document, quantityAssigned: previous.quantity }));
      }
    }
    if (!Number.isInteger(quantity) || quantity < 1 || quantity > 1_000_000) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Assignment quantity must be between 1 and 1,000,000');
    }
    if (!this.clients.some((client) => client.id === clientId) || this.archivedClientIds.has(clientId)) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Client not found');
    }
    const item = this.stockItems.find((stockItem) => stockItem.id === itemId);
    if (!item) {
      throw new ApiError(404, 'NOT_FOUND', `Stock item ${itemId} not found`);
    }
    const pendingShipment = [...this.purchaseReceipts.entries()].some(([purchaseId, receipts]) =>
      receipts.some((receipt) => {
        const receiptLine = receipt.lines.find((line) => line.stockItemId === itemId);
        if (!receiptLine) return false;
        const shipment = (this.purchaseShipments.get(purchaseId) || []).find((item) => item.receiptId === receipt.id);
        if (!shipment) return false;
        const activeParcels = shipment.parcels.filter((parcel) => parcel.status !== 'cancelled');
        if (activeParcels.length === 0) return false;
        const assigned = activeParcels.reduce((sum, parcel) => sum + parcel.lines
          .filter((line) => line.receiptLineId === receiptLine.id)
          .reduce((total, line) => total + line.quantity, 0), 0);
        const pendingForLine = activeParcels.some((parcel) => parcel.lines.some((line) => line.receiptLineId === receiptLine.id) && parcel.status !== 'delivered');
        return assigned !== receiptLine.quantity || pendingForLine;
      })
    );
    if (pendingShipment) throw new ApiError(409, 'SHIPMENT_NOT_LANDED', 'Wait for the purchase shipment to be delivered before allocating this stock');
    if (quantity > item.quantityAvailable) {
      throw new ApiError(409, 'INSUFFICIENT_STOCK', 'Requested quantity exceeds available stock');
    }
    const availableSerials=item.serialTrackingEnabled?this.stockSerials.filter((serial)=>serial.stockItemId===itemId&&serial.status==='available'&&!['open','in_repair','failed','replaced'].includes(serial.warrantyStatus)).sort((a,b)=>a.createdAt.localeCompare(b.createdAt)||a.serialNumber.localeCompare(b.serialNumber)).slice(0,quantity):[];
    if(item.serialTrackingEnabled&&availableSerials.length!==quantity)throw new ApiError(409,'INSUFFICIENT_SERIALS','Not enough available serial-tracked units to fulfil this allocation');

    const remainingCourier = item.courierAllocatedCents - (this.allocatedCourierCents.get(itemId) || 0);
    let courierShare = remainingCourier;
    if (quantity < item.quantityAvailable) {
      const numerator = BigInt(remainingCourier) * BigInt(quantity);
      const denominator = BigInt(item.quantityAvailable);
      const quotient = numerator / denominator;
      const remainder = numerator % denominator;
      courierShare = Number(quotient + (remainder * 2n >= denominator ? 1n : 0n));
    }

    const baseCourierPerUnit = Math.floor(courierShare / quantity);
    const unitsWithExtraCent = courierShare % quantity;
    const priceWithBaseCourier = Math.round((item.unitCostCents + baseCourierPerUnit) * (100 + item.markupPercent) / 100);
    const invoiceLines: Doc['lines'] = [];
    const baseQuantity = quantity - unitsWithExtraCent;
    if (baseQuantity > 0) {
      invoiceLines.push({
        description: item.description,
        qty: baseQuantity,
        unitPriceCents: priceWithBaseCourier,
        totalCents: Math.round(baseQuantity * priceWithBaseCourier),
      });
    }
    if (unitsWithExtraCent > 0) {
      const priceWithExtraCourier = Math.round((item.unitCostCents + baseCourierPerUnit + 1) * (100 + item.markupPercent) / 100);
      invoiceLines.push({
        description: item.description,
        qty: unitsWithExtraCent,
        unitPriceCents: priceWithExtraCourier,
        totalCents: Math.round(unitsWithExtraCent * priceWithExtraCourier),
      });
    }
    if (invoiceLines.length === 0 || invoiceLines.every((line) => line.unitPriceCents === priceWithBaseCourier)) {
      invoiceLines.splice(0, invoiceLines.length, {
        description: item.description,
        qty: quantity,
        unitPriceCents: priceWithBaseCourier,
        totalCents: Math.round(quantity * priceWithBaseCourier),
      });
    }

    let invoiceId = this.stockInvoiceIds.get(clientId);
    let invoice = invoiceId ? this.documents.find((doc) => doc.id === invoiceId) : undefined;
    if (!invoice || invoice.type !== 'invoice' || invoice.number !== null || invoice.archivedAt || invoice.status !== 'draft') {
      invoice = await this.createDraft({ type: 'invoice', clientId, reference: 'Stock items' });
      invoiceId = invoice.id;
      this.stockInvoiceIds.set(clientId, invoiceId);
    }
    const document = await this.updateDraft(invoice.id, { lines: [...invoice.lines, ...invoiceLines] });
    item.quantityAvailable -= quantity;
    this.allocatedCourierCents.set(itemId, (this.allocatedCourierCents.get(itemId) || 0) + courierShare);
    const client = this.clients.find((entry) => entry.id === clientId)!;
    const allocationId = `mock-stock-allocation-${Date.now()}-${this.stockAllocations.length + 1}`;
    const allocatedAt=new Date().toISOString();
    this.stockAllocations.push({ id: allocationId, itemId, itemDescription: item.description, clientId, clientName: client.name, quantity, courierCostCents: courierShare, invoiceId: document.id, invoiceNumber: document.number, createdAt: allocatedAt, reversedAt: null });
    for(const serial of availableSerials){const previous=serial.status;serial.status='allocated';serial.allocationId=allocationId;serial.updatedAt=allocatedAt;serial.events.push({id:'mock-serial-event-'+this.nextMockId++,eventType:'allocated',fromStatus:previous,toStatus:'allocated',fromWarrantyStatus:serial.warrantyStatus,toWarrantyStatus:serial.warrantyStatus,note:'Allocated to client invoice',relatedSerialId:null,occurredAt:allocatedAt});}
    if (idempotencyKey) {
      this.stockAllocationIdempotency.set(idempotencyKey, { itemId, documentId: document.id, quantity, allocationId, fingerprint });
    }
    return JSON.parse(JSON.stringify({ allocationId, item, document, quantityAssigned: quantity }));
  }

  async listSuppliers(includeArchived = false): Promise<Supplier[]> {
    const rows = includeArchived ? this.suppliers : this.suppliers.filter((item) => !item.archivedAt);
    return JSON.parse(JSON.stringify(rows));
  }

  async createSupplier(input: SupplierInput): Promise<Supplier> {
    const name = input.name.trim();
    if (!name || name.length > 160 || input.paymentTermsDays < 0 || input.paymentTermsDays > 365 || input.leadTimeDays < 0 || input.leadTimeDays > 365) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid supplier details');
    }
    if (this.suppliers.some((item) => item.name.toLowerCase() === name.toLowerCase())) {
      throw new ApiError(409, 'NAME_ALREADY_EXISTS', 'A supplier with this name already exists');
    }
    const now = new Date().toISOString();
    const supplier: Supplier = { ...input, name, id: `supplier-${Date.now()}-${Math.floor(Math.random() * 1000)}`, archivedAt: null, createdAt: now, updatedAt: now };
    this.suppliers.push(supplier);
    this.supplierIds.set(name.toLowerCase(), supplier.id);
    return JSON.parse(JSON.stringify(supplier));
  }

  async updateSupplier(id: string, input: SupplierInput): Promise<Supplier> {
    const index = this.suppliers.findIndex((item) => item.id === id);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', `Supplier ${id} not found`);
    if (this.suppliers[index].archivedAt) throw new ApiError(409, 'SUPPLIER_ARCHIVED', 'Restore the supplier before editing it');
    const name = input.name.trim();
    if (!name || this.suppliers.some((item) => item.id !== id && item.name.toLowerCase() === name.toLowerCase())) {
      throw new ApiError(409, 'NAME_ALREADY_EXISTS', 'A supplier with this name already exists');
    }
    const previousName = this.suppliers[index].name.toLowerCase();
    const updated = { ...this.suppliers[index], ...input, name, updatedAt: new Date().toISOString() };
    this.suppliers[index] = updated;
    if (this.supplierIds.get(previousName) === id) this.supplierIds.delete(previousName);
    this.supplierIds.set(name.toLowerCase(), id);
    return JSON.parse(JSON.stringify(updated));
  }

  async setSupplierArchived(id: string, archived: boolean): Promise<Supplier> {
    const index = this.suppliers.findIndex((item) => item.id === id);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', `Supplier ${id} not found`);
    const updated = { ...this.suppliers[index], archivedAt: archived ? new Date().toISOString() : null, updatedAt: new Date().toISOString() };
    this.suppliers[index] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async listCouriers(includeArchived = false): Promise<Courier[]> {
    const rows = (includeArchived ? this.couriers : this.couriers.filter((item) => !item.archivedAt)).map((item) => ({
      ...item,
      services: includeArchived ? item.services : item.services.filter((service) => !service.archivedAt),
    }));
    return JSON.parse(JSON.stringify(rows));
  }

  async createCourier(input: CourierInput): Promise<Courier> {
    const name = input.name.trim();
    if (!name || (input.trackingUrl && !/^https?:\/\//i.test(input.trackingUrl))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid courier details');
    }
    if (this.couriers.some((item) => item.name.toLowerCase() === name.toLowerCase())) {
      throw new ApiError(409, 'NAME_ALREADY_EXISTS', 'A courier with this name already exists');
    }
    const now = new Date().toISOString();
    const courier: Courier = { ...input, name, id: `courier-${Date.now()}-${Math.floor(Math.random() * 1000)}`, archivedAt: null, createdAt: now, updatedAt: now, services: [] };
    this.couriers.push(courier);
    return JSON.parse(JSON.stringify(courier));
  }

  async updateCourier(id: string, input: CourierInput): Promise<Courier> {
    const index = this.couriers.findIndex((item) => item.id === id);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', `Courier ${id} not found`);
    if (this.couriers[index].archivedAt) throw new ApiError(409, 'COURIER_ARCHIVED', 'Restore the courier before editing it');
    const name = input.name.trim();
    if (!name || this.couriers.some((item) => item.id !== id && item.name.toLowerCase() === name.toLowerCase())) {
      throw new ApiError(409, 'NAME_ALREADY_EXISTS', 'A courier with this name already exists');
    }
    const updated = { ...this.couriers[index], ...input, name, updatedAt: new Date().toISOString() };
    this.couriers[index] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async setCourierArchived(id: string, archived: boolean): Promise<Courier> {
    const index = this.couriers.findIndex((item) => item.id === id);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', `Courier ${id} not found`);
    const updated = { ...this.couriers[index], archivedAt: archived ? new Date().toISOString() : null, updatedAt: new Date().toISOString() };
    this.couriers[index] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async createCourierService(courierId: string, input: CourierServiceInput): Promise<CourierService> {
    const index = this.couriers.findIndex((item) => item.id === courierId);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', `Courier ${courierId} not found`);
    const courier = this.couriers[index];
    if (courier.archivedAt) throw new ApiError(409, 'COURIER_ARCHIVED', 'Restore the courier before adding services');
    if (courier.services.some((item) => item.name.toLowerCase() === input.name.trim().toLowerCase())) {
      throw new ApiError(409, 'NAME_ALREADY_EXISTS', 'This courier already has a service with that name');
    }
    if (!input.name.trim() || !['flat', 'per_kg', 'per_km', 'zone', 'percent_value', 'manual'].includes(input.pricingModel) ||
      [input.baseCents, input.perKgCents, input.perKmCents, input.minimumCents, input.freeOverCents ?? 0].some((value) => value < 0) ||
      !Number.isFinite(input.fuelSurchargePercent) || input.fuelSurchargePercent < 0 || input.fuelSurchargePercent > 100) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid courier service details');
    }
    const now = new Date().toISOString();
    const service: CourierService = { ...input, id: `courier-service-${Date.now()}-${Math.floor(Math.random() * 1000)}`, courierId, archivedAt: null, createdAt: now, updatedAt: now };
    this.couriers[index] = { ...courier, services: [...courier.services, service] };
    return JSON.parse(JSON.stringify(service));
  }

  async updateCourierService(id: string, input: CourierServiceInput): Promise<CourierService> {
    const courierIndex = this.couriers.findIndex((item) => item.services.some((service) => service.id === id));
    if (courierIndex < 0) throw new ApiError(404, 'NOT_FOUND', `Courier service ${id} not found`);
    const courier = this.couriers[courierIndex];
    if (courier.archivedAt) throw new ApiError(409, 'COURIER_ARCHIVED', 'Restore the courier before editing its services');
    const serviceIndex = courier.services.findIndex((item) => item.id === id);
    if (courier.services[serviceIndex].archivedAt) throw new ApiError(409, 'COURIER_SERVICE_ARCHIVED', 'Restore the courier service before editing it');
    if (courier.services.some((item) => item.id !== id && item.name.toLowerCase() === input.name.trim().toLowerCase())) {
      throw new ApiError(409, 'NAME_ALREADY_EXISTS', 'This courier already has a service with that name');
    }
    if (!input.name.trim() || !['flat', 'per_kg', 'per_km', 'zone', 'percent_value', 'manual'].includes(input.pricingModel) ||
      [input.baseCents, input.perKgCents, input.perKmCents, input.minimumCents, input.freeOverCents ?? 0].some((value) => value < 0) ||
      !Number.isFinite(input.fuelSurchargePercent) || input.fuelSurchargePercent < 0 || input.fuelSurchargePercent > 100) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid courier service details');
    }
    const updated = { ...courier.services[serviceIndex], ...input, updatedAt: new Date().toISOString() };
    const services = [...courier.services]; services[serviceIndex] = updated;
    this.couriers[courierIndex] = { ...courier, services };
    return JSON.parse(JSON.stringify(updated));
  }

  async setCourierServiceArchived(id: string, archived: boolean): Promise<CourierService> {
    const courierIndex = this.couriers.findIndex((item) => item.services.some((service) => service.id === id));
    if (courierIndex < 0) throw new ApiError(404, 'NOT_FOUND', `Courier service ${id} not found`);
    const courier = this.couriers[courierIndex];
    const serviceIndex = courier.services.findIndex((item) => item.id === id);
    const updated = { ...courier.services[serviceIndex], archivedAt: archived ? new Date().toISOString() : null, updatedAt: new Date().toISOString() };
    const services = [...courier.services]; services[serviceIndex] = updated;
    this.couriers[courierIndex] = { ...courier, services };
    return JSON.parse(JSON.stringify(updated));
  }


  async listPurchases(filters: { supplierId?: string; status?: PurchaseStatus; from?: ISODate; to?: ISODate } = {}): Promise<Purchase[]> {
    return JSON.parse(JSON.stringify(this.purchases.filter((purchase) =>
      (!filters.supplierId || purchase.supplierId === filters.supplierId) &&
      (!filters.status || purchase.status === filters.status) &&
      (!filters.from || purchase.orderDate >= filters.from) &&
      (!filters.to || purchase.orderDate <= filters.to)
    ).sort((a, b) => b.orderDate.localeCompare(a.orderDate) || b.reference.localeCompare(a.reference))));
  }

  async createPurchase(input: PurchaseInput, idempotencyKey: string): Promise<Purchase> {
    const key = idempotencyKey.trim();
    if (!key || key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key)) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'A valid Idempotency-Key is required');
    }
    const fingerprint = JSON.stringify(input);
    const previous = this.purchaseIdempotency.get(key);
    if (previous) {
      if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different purchase');
      const existing = this.purchases.find((purchase) => purchase.id === previous.purchaseId);
      if (!existing) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'The original purchase no longer exists');
      return JSON.parse(JSON.stringify(existing));
    }
    const supplier = this.suppliers.find((item) => item.id === input.supplierId && !item.archivedAt);
    if (!supplier) throw new ApiError(404, 'NOT_FOUND', 'Active supplier not found');
    if (!/^\d{4}-\d{2}-\d{2}$/.test(input.orderDate) || !input.lines.length || input.lines.length > 100) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Purchase date and at least one purchase line are required');
    }
    if (input.expectedDate && input.expectedDate < input.orderDate) throw new ApiError(400, 'VALIDATION_FAILED', 'Expected date must be on or after the order date');
    const now = new Date().toISOString();
    const year = input.orderDate.slice(0, 4);
    const sequence = this.purchases.filter((purchase) => purchase.reference.startsWith('PO-' + year + '-')).length + 1;
    const id = 'mock-purchase-' + Date.now() + '-' + this.nextMockId++;
    const lines = input.lines.map((line, index) => {
      if (!line.description.trim() || !Number.isInteger(line.quantity) || line.quantity < 1 || !Number.isInteger(line.unitCostCents) || line.unitCostCents <= 0 || !Number.isInteger(line.weightGrams ?? 0) || (line.weightGrams ?? 0) < 0 || (line.weightGrams ?? 0) > 1_000_000_000 || ![8, 9, 10].includes(line.markupPercent)) {
        throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid purchase line ' + (index + 1));
      }
      return { ...line, weightGrams: line.weightGrams ?? 0, id: 'mock-purchase-line-' + Date.now() + '-' + this.nextMockId++, purchaseId: id, description: line.description.trim(), quantityOrdered: line.quantity, quantityReceived: 0, notes: line.notes || '' };
    });
    const purchase: Purchase = {
      id, supplierId: supplier.id, supplierName: supplier.name, reference: 'PO-' + year + '-' + String(sequence).padStart(3, '0'),
      supplierInvoiceNumber: input.supplierInvoiceNumber.trim(), orderDate: input.orderDate, expectedDate: input.expectedDate,
      status: 'draft', currency: 'ZAR', notes: input.notes.trim(), lines,
      totalCents: lines.reduce((total, line) => total + line.unitCostCents * line.quantityOrdered, 0),
      createdAt: now, updatedAt: now,
    };
    this.purchases.push(purchase);
    this.purchaseIdempotency.set(key, { fingerprint, purchaseId: id });
    return JSON.parse(JSON.stringify(purchase));
  }

  async updatePurchase(id: string, input: PurchaseUpdateInput): Promise<Purchase> {
    const index = this.purchases.findIndex((purchase) => purchase.id === id);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    const current = this.purchases[index];
    if (current.status !== 'draft') throw new ApiError(409, 'PURCHASE_NOT_EDITABLE', 'Only draft purchases can be edited');
    if (input.expectedDate && input.expectedDate < current.orderDate) throw new ApiError(400, 'VALIDATION_FAILED', 'Expected date must be on or after order date');
    const updated = { ...current, ...input, updatedAt: new Date().toISOString() };
    this.purchases[index] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async setPurchaseStatus(id: string, status: 'ordered' | 'cancelled'): Promise<Purchase> {
    const index = this.purchases.findIndex((purchase) => purchase.id === id);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    const current = this.purchases[index];
    const allowed = (current.status === 'draft' && (status === 'ordered' || status === 'cancelled')) ||
      ((current.status === 'ordered' || current.status === 'partially_received') && status === 'cancelled');
    if (!allowed) throw new ApiError(409, 'PURCHASE_STATUS_CONFLICT', 'Purchase cannot make that status transition');
    const updated = { ...current, status, updatedAt: new Date().toISOString() };
    this.purchases[index] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async addPurchaseLine(id: string, input: PurchaseLineInput, idempotencyKey = ''): Promise<Purchase> {
    const purchase = this.purchases.find((item) => item.id === id);
    if (!purchase) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    const key = idempotencyKey.trim();
    if (idempotencyKey && (key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key))) throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid purchase line idempotency key');
    const normalized = { ...input, description: input.description.trim(), weightGrams: input.weightGrams ?? 0, notes: (input.notes || '').trim() };
    const fingerprint = JSON.stringify({ purchaseId: id, input: normalized });
    if (key) {
      const previous = this.purchaseLineIdempotency.get(key);
      if (previous) {
        if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different purchase line');
        if (!purchase.lines.some((line) => line.id === previous.lineId)) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'The purchase line created by this key no longer exists');
        return JSON.parse(JSON.stringify(purchase));
      }
    }
    if (purchase.status !== 'draft') throw new ApiError(409, 'PURCHASE_NOT_EDITABLE', 'Only draft purchases can be edited');
    if (!input.description.trim() || !Number.isInteger(input.quantity) || input.quantity < 1 || input.unitCostCents <= 0 || !Number.isInteger(input.weightGrams ?? 0) || (input.weightGrams ?? 0) < 0 || (input.weightGrams ?? 0) > 1_000_000_000 || ![8, 9, 10].includes(input.markupPercent)) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid purchase line');
    }
    const line = { ...input, weightGrams: input.weightGrams ?? 0, id: 'mock-purchase-line-' + Date.now() + '-' + this.nextMockId++, purchaseId: id, description: input.description.trim(), quantityOrdered: input.quantity, quantityReceived: 0, notes: input.notes || '' };
    purchase.lines.push(line);
    purchase.totalCents += line.quantityOrdered * line.unitCostCents;
    purchase.updatedAt = new Date().toISOString();
    if (key) this.purchaseLineIdempotency.set(key, { fingerprint, purchaseId: id, lineId: line.id });
    return JSON.parse(JSON.stringify(purchase));
  }

  async updatePurchaseLine(id: string, lineId: string, input: PurchaseLineInput): Promise<Purchase> {
    const purchase = this.purchases.find((item) => item.id === id);
    const line = purchase?.lines.find((item) => item.id === lineId);
    if (!purchase || !line) throw new ApiError(404, 'NOT_FOUND', 'Purchase line not found');
    if (purchase.status !== 'draft') throw new ApiError(409, 'PURCHASE_NOT_EDITABLE', 'Only draft purchases can be edited');
    if (!input.description.trim() || !Number.isInteger(input.quantity) || input.quantity < 1 || input.unitCostCents <= 0 || !Number.isInteger(input.weightGrams ?? 0) || (input.weightGrams ?? 0) < 0 || (input.weightGrams ?? 0) > 1_000_000_000 || ![8, 9, 10].includes(input.markupPercent)) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid purchase line');
    }
    purchase.totalCents -= line.quantityOrdered * line.unitCostCents;
    Object.assign(line, input, { weightGrams: input.weightGrams ?? 0, description: input.description.trim(), quantityOrdered: input.quantity, quantityReceived: 0 });
    purchase.totalCents += line.quantityOrdered * line.unitCostCents;
    purchase.updatedAt = new Date().toISOString();
    return JSON.parse(JSON.stringify(purchase));
  }

  async deletePurchaseLine(id: string, lineId: string): Promise<Purchase> {
    const purchase = this.purchases.find((item) => item.id === id);
    if (!purchase) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    if (purchase.status !== 'draft') throw new ApiError(409, 'PURCHASE_NOT_EDITABLE', 'Only draft purchases can be edited');
    const line = purchase.lines.find((item) => item.id === lineId);
    if (!line) throw new ApiError(404, 'NOT_FOUND', 'Purchase line not found');
    if (purchase.lines.length <= 1) throw new ApiError(409, 'PURCHASE_LINE_REQUIRED', 'A purchase must retain at least one line');
    purchase.lines = purchase.lines.filter((item) => item.id !== lineId);
    purchase.totalCents -= line.quantityOrdered * line.unitCostCents;
    purchase.updatedAt = new Date().toISOString();
    return JSON.parse(JSON.stringify(purchase));
  }

  async listPurchaseReceipts(id: string): Promise<PurchaseReceipt[]> {
    if (!this.purchases.some((purchase) => purchase.id === id)) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    return JSON.parse(JSON.stringify(this.purchaseReceipts.get(id) || []));
  }

  async receivePurchase(id: string, input: ReceivePurchaseInput, idempotencyKey: string): Promise<PurchaseReceiptResult> {
    const key = idempotencyKey.trim();
    if (!key || key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key)) throw new ApiError(400, 'VALIDATION_FAILED', 'A valid Idempotency-Key is required');
    const fingerprint = JSON.stringify({ purchaseId: id, input });
    const previous = this.receiptIdempotency.get(key);
    if (previous) {
      if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was used for a different receipt');
      return JSON.parse(JSON.stringify(previous.result));
    }
    const purchase = this.purchases.find((item) => item.id === id);
    if (!purchase) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    if (!['ordered', 'partially_received'].includes(purchase.status)) throw new ApiError(409, 'PURCHASE_NOT_RECEIVABLE', 'Only ordered or partially received purchases can receive stock');
    if (!input.lines.length || input.lines.length > 100 || new Set(input.lines.map((line) => line.lineId)).size !== input.lines.length) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Add unique receipt lines');
    }
    const requested = input.lines.map((entry) => {
      const line = purchase.lines.find((item) => item.id === entry.lineId);
      if (!line || !Number.isInteger(entry.quantity) || entry.quantity < 1 || entry.quantity > line.quantityOrdered - line.quantityReceived) {
        throw new ApiError(409, 'RECEIPT_QUANTITY_EXCEEDED', 'Receipt quantity exceeds the outstanding ordered quantity');
      }
      return { line, quantity: entry.quantity };
    });
    const receiptId = 'mock-receipt-' + Date.now() + '-' + this.nextMockId++;
    const receivedAt = new Date().toISOString();
    const supplier = this.suppliers.find((item) => item.id === purchase.supplierId);
    const intakeId = 'mock-purchase-intake-' + receiptId;
    const receiptLines: PurchaseReceipt['lines'] = [];
    const items: StockItem[] = [];
    for (const entry of requested) {
      entry.line.quantityReceived += entry.quantity;
      const stockItemId = 'mock-stock-' + Date.now() + '-' + this.nextMockId++;
      const item: StockItem = {
        id: stockItemId, intakeId, source: 'purchase', supplier: supplier?.name || purchase.supplierName,
        supplierId: purchase.supplierId, couriered: false, courierCostCents: 0, courierAllocationBasis: 'value',
        description: entry.line.description, weightGrams: entry.line.weightGrams, quantityReceived: entry.quantity, quantityAvailable: entry.quantity,
        unitCostCents: entry.line.unitCostCents, markupPercent: entry.line.markupPercent,
        courierAllocatedCents: 0, createdAt: receivedAt, serialTrackingEnabled: false,
      };
      this.stockItems.push(item);
      items.push(item);
      receiptLines.push({ id: 'mock-receipt-line-' + this.nextMockId++, purchaseLineId: entry.line.id, description: entry.line.description, quantity: entry.quantity, stockItemId });
    }
    const complete = purchase.lines.every((line) => line.quantityReceived >= line.quantityOrdered);
    purchase.status = complete ? 'received' : 'partially_received';
    purchase.updatedAt = receivedAt;
    const receipt: PurchaseReceipt = { id: receiptId, receivedAt, lines: receiptLines };
    const receipts = this.purchaseReceipts.get(id) || [];
    receipts.push(receipt);
    this.purchaseReceipts.set(id, receipts);
    const result: PurchaseReceiptResult = { receiptId, receivedAt, purchase: JSON.parse(JSON.stringify(purchase)), items: JSON.parse(JSON.stringify(items)) };
    this.receiptIdempotency.set(key, { fingerprint, result });
    return JSON.parse(JSON.stringify(result));
  }

  async listPurchaseShipments(id: string): Promise<PurchaseShipment[]> {
    if (!this.purchases.some((purchase) => purchase.id === id)) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    return JSON.parse(JSON.stringify(this.purchaseShipments.get(id) || []));
  }

  async createPurchaseShipment(id: string, input: PurchaseShipmentInput, idempotencyKey: string): Promise<PurchaseShipment> {
    const key = idempotencyKey.trim();
    if (!key || key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key)) throw new ApiError(400, 'VALIDATION_FAILED', 'A valid Idempotency-Key is required');
    const allocationBasis = input.allocationBasis || 'value';
    if (!['value', 'quantity', 'weight', 'equal'].includes(allocationBasis)) throw new ApiError(400, 'VALIDATION_FAILED', 'Choose value, quantity, weight or equal');
    const normalizedInput = { ...input, allocationBasis };
    const fingerprint = JSON.stringify({ purchaseId: id, input: normalizedInput });
    const previous = this.shipmentIdempotency.get(key);
    if (previous) {
      if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was used for a different shipment');
      const existing = (this.purchaseShipments.get(id) || []).find((item) => item.id === previous.shipmentId);
      if (!existing) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'The original shipment no longer exists');
      return JSON.parse(JSON.stringify(existing));
    }
    const purchase = this.purchases.find((item) => item.id === id);
    const receipt = (this.purchaseReceipts.get(id) || []).find((item) => item.id === input.receiptId);
    const courier = this.couriers.find((item) => item.id === input.courierId && !item.archivedAt);
    if (!purchase || !receipt) throw new ApiError(404, 'NOT_FOUND', 'Purchase receipt not found');
    if (!courier) throw new ApiError(404, 'NOT_FOUND', 'Active courier not found');
    if ((this.purchaseShipments.get(id) || []).some((item) => item.receiptId === receipt.id)) throw new ApiError(409, 'RECEIPT_ALREADY_SHIPPED', 'This receipt already has a shipment');
    if (receipt.lines.some((line) => this.stockAllocations.some((allocation) => allocation.itemId === line.stockItemId && !allocation.reversedAt))) {
      throw new ApiError(409, 'SHIPMENT_STOCK_ALREADY_ALLOCATED', 'Reverse active stock allocations before adding freight');
    }
    const service = input.courierServiceId ? courier.services.find((item) => item.id === input.courierServiceId && !item.archivedAt) : undefined;
    if (input.courierServiceId && !service) throw new ApiError(400, 'VALIDATION_FAILED', 'Courier service does not belong to the selected active courier');
    if (!input.waybill.trim() || input.chargeCents < 0 || !Number.isInteger(input.chargeCents)) throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid shipment details');
    const selectedLines = input.lines?.length ? input.lines : receipt.lines.map((line) => ({ receiptLineId: line.id, quantity: line.quantity }));
    if (selectedLines.length > 100 || selectedLines.some((line) => !line.receiptLineId || !Number.isInteger(line.quantity) || line.quantity < 1) || new Set(selectedLines.map((line) => line.receiptLineId)).size !== selectedLines.length) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Parcel lines must contain unique receipt lines and positive quantities');
    }
    const parcelLines = selectedLines.map((line) => {
      const receiptLine = receipt.lines.find((candidate) => candidate.id === line.receiptLineId);
      if (!receiptLine || line.quantity > receiptLine.quantity) throw new ApiError(400, 'VALIDATION_FAILED', 'Parcel quantity exceeds the received quantity');
      const item = this.stockItems.find((stock) => stock.id === receiptLine.stockItemId);
      if (!item) throw new ApiError(409, 'INVALID_LANDED_COST', 'Receipt stock item is missing');
      if (allocationBasis === 'weight' && item.weightGrams <= 0) throw new ApiError(422, 'VALIDATION_FAILED', 'Weight-based freight allocation requires a positive weight in grams for every item');
      return { receiptLineId: receiptLine.id, stockItemId: item.id, description: item.description, quantity: line.quantity, item };
    });
    const now = new Date().toISOString();
    const idValue = 'mock-shipment-' + Date.now() + '-' + this.nextMockId++;
    const trackingUrl = courier.trackingUrl.includes('{waybill}') ? courier.trackingUrl.replaceAll('{waybill}', encodeURIComponent(input.waybill)) : '';
    const primaryParcel: PurchaseShipmentParcel = {
      id: idValue, shipmentId: idValue, isPrimary: true, courierId: courier.id, courierName: courier.name,
      courierServiceId: service?.id || null, courierService: service?.name || null, trackingUrl,
      waybill: input.waybill.trim(), status: 'booked', shippedAt: input.shippedAt || null, expectedAt: input.expectedAt || null,
      deliveredAt: null, chargeCents: input.chargeCents, allocationBasis, notes: input.notes.trim(), createdAt: now, updatedAt: now,
      lines: parcelLines.map(({ receiptLineId, stockItemId, description, quantity }) => ({ receiptLineId, stockItemId, description, quantity })),
      events: [{ id: 'mock-shipment-event-' + this.nextMockId++, fromStatus: null, toStatus: 'booked', note: 'Shipment recorded', occurredAt: now }],
      allocations: [],
    };
    const shipment: PurchaseShipment = {
      id: idValue, purchaseId: id, receiptId: receipt.id, courierId: courier.id, courierName: courier.name,
      courierServiceId: service?.id || null, courierService: service?.name || null, trackingUrl,
      waybill: input.waybill.trim(), status: 'booked', shippedAt: input.shippedAt || null, expectedAt: input.expectedAt || null,
      deliveredAt: null, chargeCents: input.chargeCents, allocationBasis, notes: input.notes.trim(), createdAt: now, updatedAt: now,
      events: primaryParcel.events, allocations: [], parcels: [primaryParcel],
    };
    const rows = this.purchaseShipments.get(id) || [];
    rows.push(shipment);
    this.purchaseShipments.set(id, rows);
    this.shipmentIdempotency.set(key, { fingerprint, shipmentId: idValue });
    return JSON.parse(JSON.stringify(shipment));
  }

  async createPurchaseShipmentParcel(id: string, input: PurchaseShipmentParcelInput, idempotencyKey: string): Promise<PurchaseShipmentParcel> {
    const key = idempotencyKey.trim();
    if (!key || key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key)) throw new ApiError(400, 'VALIDATION_FAILED', 'A valid Idempotency-Key is required');
    const shipment = [...this.purchaseShipments.values()].flat().find((item) => item.id === id);
    if (!shipment) throw new ApiError(404, 'NOT_FOUND', 'Shipment not found');
    const fingerprint = JSON.stringify({ shipmentId: id, input });
    const previous = this.shipmentParcelIdempotency.get(key);
    if (previous) {
      if (previous.fingerprint !== fingerprint || previous.shipmentId !== id) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This key was used for a different parcel');
      const existing = shipment.parcels.find((parcel) => parcel.id === previous.parcelId);
      if (!existing) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'The original parcel no longer exists');
      return JSON.parse(JSON.stringify(existing));
    }
    if (shipment.status === 'cancelled') throw new ApiError(409, 'SHIPMENT_CANCELLED', 'A cancelled shipment group cannot accept new parcels');
    const courier = this.couriers.find((item) => item.id === input.courierId && !item.archivedAt);
    if (!courier) throw new ApiError(404, 'NOT_FOUND', 'Active courier not found');
    const service = input.courierServiceId ? courier.services.find((item) => item.id === input.courierServiceId && !item.archivedAt) : undefined;
    if (input.courierServiceId && !service) throw new ApiError(400, 'VALIDATION_FAILED', 'Courier service does not belong to the selected active courier');
    const allocationBasis = input.allocationBasis || 'value';
    if (!['value', 'quantity', 'weight', 'equal'].includes(allocationBasis) || !input.waybill.trim() || input.chargeCents < 0 || !Number.isInteger(input.chargeCents) || !input.lines?.length) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid parcel details');
    }
    const receipt = (this.purchaseReceipts.get(shipment.purchaseId) || []).find((item) => item.id === shipment.receiptId);
    if (!receipt) throw new ApiError(409, 'NOT_FOUND', 'Shipment receipt not found');
    const seen = new Set<string>();
    const lines = input.lines.map((requested) => {
      if (!requested.receiptLineId || !Number.isInteger(requested.quantity) || requested.quantity < 1 || seen.has(requested.receiptLineId)) throw new ApiError(400, 'VALIDATION_FAILED', 'Parcel lines must be unique and have positive quantities');
      seen.add(requested.receiptLineId);
      const receiptLine = receipt.lines.find((line) => line.id === requested.receiptLineId);
      if (!receiptLine) throw new ApiError(400, 'VALIDATION_FAILED', 'Parcel line does not belong to this receipt');
      const assigned = shipment.parcels.filter((parcel) => parcel.status !== 'cancelled').reduce((sum, parcel) => sum + parcel.lines.filter((line) => line.receiptLineId === requested.receiptLineId).reduce((total, line) => total + line.quantity, 0), 0);
      if (requested.quantity > receiptLine.quantity - assigned) throw new ApiError(409, 'PARCEL_QUANTITY_EXCEEDED', 'Parcel quantity exceeds the unassigned quantity remaining on this receipt line');
      const item = this.stockItems.find((stock) => stock.id === receiptLine.stockItemId);
      if (!item) throw new ApiError(409, 'INVALID_LANDED_COST', 'Receipt stock item is missing');
      if (allocationBasis === 'weight' && item.weightGrams <= 0) throw new ApiError(422, 'VALIDATION_FAILED', 'Weight-based freight allocation requires a positive weight in grams for every item');
      if (this.stockAllocations.some((allocation) => allocation.itemId === item.id && !allocation.reversedAt)) throw new ApiError(409, 'SHIPMENT_STOCK_ALREADY_ALLOCATED', 'Reverse active stock allocations before adding parcel freight');
      return { receiptLineId: receiptLine.id, stockItemId: item.id, description: item.description, quantity: requested.quantity };
    });
    const now = new Date().toISOString();
    const idValue = 'mock-parcel-' + Date.now() + '-' + this.nextMockId++;
    const trackingUrl = courier.trackingUrl.includes('{waybill}') ? courier.trackingUrl.replaceAll('{waybill}', encodeURIComponent(input.waybill)) : '';
    const parcel: PurchaseShipmentParcel = {
      id: idValue, shipmentId: id, isPrimary: false, courierId: courier.id, courierName: courier.name,
      courierServiceId: service?.id || null, courierService: service?.name || null, trackingUrl,
      waybill: input.waybill.trim(), status: 'booked', shippedAt: input.shippedAt || null, expectedAt: input.expectedAt || null,
      deliveredAt: null, chargeCents: input.chargeCents, allocationBasis, notes: input.notes.trim(), createdAt: now, updatedAt: now,
      lines, events: [{ id: 'mock-parcel-event-' + this.nextMockId++, fromStatus: null, toStatus: 'booked', note: 'Additional parcel recorded', occurredAt: now }],
      allocations: [],
    };
    shipment.parcels.push(parcel);
    this.refreshMockShipment(shipment);
    this.shipmentParcelIdempotency.set(key, { fingerprint, shipmentId: id, parcelId: idValue });
    return JSON.parse(JSON.stringify(parcel));
  }

  async setPurchaseShipmentStatus(id: string, status: PurchaseShipmentStatus, note = ''): Promise<PurchaseShipment> {
    const shipment = [...this.purchaseShipments.values()].flat().find((item) => item.id === id);
    if (!shipment) throw new ApiError(404, 'NOT_FOUND', 'Shipment not found');
    const primary = shipment.parcels.find((parcel) => parcel.isPrimary);
    if (!primary) throw new ApiError(409, 'SHIPMENT_PARCEL_MISSING', 'Primary parcel is missing');
    const allowed: Record<PurchaseShipmentStatus, PurchaseShipmentStatus[]> = {
      booked: ['in_transit', 'cancelled'], in_transit: ['delivered', 'exception', 'cancelled'],
      exception: ['in_transit', 'cancelled'], delivered: [], cancelled: [],
    };
    if (!allowed[primary.status].includes(status)) throw new ApiError(409, 'SHIPMENT_STATUS_CONFLICT', 'Shipment cannot make that status transition');
    if (note.length > 1000) throw new ApiError(400, 'VALIDATION_FAILED', 'Shipment status note is too long');
    if (status === 'cancelled' && shipment.parcels.some((parcel) => !parcel.isPrimary && parcel.status === 'delivered')) throw new ApiError(409, 'SHIPMENT_PARCEL_ALREADY_DELIVERED', 'A shipment group cannot be cancelled after an additional parcel has been delivered');
    const now = new Date().toISOString();
    if (status === 'delivered') this.allocateMockShipmentParcel(shipment, primary, now);
    const fromStatus = primary.status;
    primary.status = status;
    primary.updatedAt = now;
    if (status === 'delivered') primary.deliveredAt = now;
    primary.events.push({ id: 'mock-shipment-event-' + this.nextMockId++, fromStatus, toStatus: status, note, occurredAt: now });
    if (status === 'cancelled') {
      for (const parcel of shipment.parcels.filter((item) => !item.isPrimary && item.status !== 'cancelled')) {
        const previousStatus = parcel.status;
        parcel.status = 'cancelled';
        parcel.updatedAt = now;
        parcel.events.push({ id: 'mock-parcel-event-' + this.nextMockId++, fromStatus: previousStatus, toStatus: 'cancelled', note: 'Shipment group cancelled', occurredAt: now });
      }
    }
    shipment.updatedAt = now;
    this.refreshMockShipment(shipment);
    return JSON.parse(JSON.stringify(shipment));
  }

  async setPurchaseShipmentParcelStatus(id: string, parcelId: string, status: PurchaseShipmentStatus, note = ''): Promise<PurchaseShipmentParcel> {
    const shipment = [...this.purchaseShipments.values()].flat().find((item) => item.id === id);
    if (!shipment) throw new ApiError(404, 'NOT_FOUND', 'Shipment not found');
    const parcel = shipment.parcels.find((item) => item.id === parcelId);
    if (!parcel) throw new ApiError(404, 'NOT_FOUND', 'Shipment parcel not found');
    if (parcel.isPrimary) {
      await this.setPurchaseShipmentStatus(id, status, note);
      return JSON.parse(JSON.stringify(parcel));
    }
    const allowed: Record<PurchaseShipmentStatus, PurchaseShipmentStatus[]> = {
      booked: ['in_transit', 'cancelled'], in_transit: ['delivered', 'exception', 'cancelled'],
      exception: ['in_transit', 'cancelled'], delivered: [], cancelled: [],
    };
    if (!allowed[parcel.status].includes(status)) throw new ApiError(409, 'SHIPMENT_PARCEL_STATUS_CONFLICT', 'Parcel cannot make that status transition');
    if (note.length > 1000) throw new ApiError(400, 'VALIDATION_FAILED', 'Parcel status note is too long');
    const now = new Date().toISOString();
    if (status === 'delivered') this.allocateMockShipmentParcel(shipment, parcel, now);
    const fromStatus = parcel.status;
    parcel.status = status;
    parcel.updatedAt = now;
    if (status === 'delivered') parcel.deliveredAt = now;
    parcel.events.push({ id: 'mock-parcel-event-' + this.nextMockId++, fromStatus, toStatus: status, note, occurredAt: now });
    this.refreshMockShipment(shipment);
    return JSON.parse(JSON.stringify(parcel));
  }

  private allocateMockShipmentParcel(shipment: PurchaseShipment, parcel: PurchaseShipmentParcel, now: string): void {
    const items = parcel.lines.map((line) => {
      const item = this.stockItems.find((stock) => stock.id === line.stockItemId);
      if (!item) throw new ApiError(409, 'INVALID_LANDED_COST', 'Parcel stock item is missing');
      if (parcel.allocationBasis === 'weight' && item.weightGrams <= 0) throw new ApiError(422, 'VALIDATION_FAILED', 'Weight-based freight allocation requires a positive weight in grams for every item');
      const valueWeight = BigInt(item.unitCostCents) * BigInt(line.quantity);
      const weight = parcel.allocationBasis === 'quantity' ? BigInt(line.quantity)
        : parcel.allocationBasis === 'equal' ? 1n
        : parcel.allocationBasis === 'weight' ? BigInt(item.weightGrams) * BigInt(line.quantity)
        : valueWeight;
      return { line, item, valueWeight, weight };
    });
    const total = items.reduce((sum, item) => sum + item.weight, 0n);
    if (total <= 0n) throw new ApiError(409, 'INVALID_LANDED_COST', 'Parcel has no positive allocation weight');
    const shares = items.map((item) => Number((BigInt(parcel.chargeCents) * item.weight) / total));
    let remainder = parcel.chargeCents - shares.reduce((sum, value) => sum + value, 0);
    const remainders = items.map((item, index) => ({ index, value: (BigInt(parcel.chargeCents) * item.weight) % total })).sort((a, b) => a.value === b.value ? a.index - b.index : (a.value > b.value ? -1 : 1));
    for (let i = 0; i < remainder; i++) shares[remainders[i].index]++;
    items.forEach(({ line, item, weight }, index) => {
      item.couriered = true;
      item.courierCostCents += parcel.chargeCents;
      item.courierAllocatedCents += shares[index];
      item.courierAllocationBasis = item.courierAllocationBasis === parcel.allocationBasis ? parcel.allocationBasis : 'mixed';
      parcel.allocations.push({ stockItemId: item.id, description: item.description, quantity: line.quantity, allocatedCents: shares[index], allocationBasis: parcel.allocationBasis, allocationWeight: Number(weight) });
    });
    void now;
  }

  private refreshMockShipment(shipment: PurchaseShipment): void {
    const parcels = shipment.parcels;
    shipment.chargeCents = parcels.reduce((sum, parcel) => sum + parcel.chargeCents, 0);
    const bases = new Set(parcels.map((parcel) => parcel.allocationBasis));
    shipment.allocationBasis = bases.size > 1 ? 'mixed' : parcels[0]?.allocationBasis || 'value';
    const statuses = parcels.map((parcel) => parcel.status);
    if (statuses.every((status) => status === 'delivered')) shipment.status = 'delivered';
    else if (statuses.every((status) => status === 'cancelled')) shipment.status = 'cancelled';
    else if (statuses.includes('exception') || statuses.includes('cancelled')) shipment.status = 'exception';
    else if (statuses.includes('in_transit')) shipment.status = 'in_transit';
    else shipment.status = 'booked';
    shipment.deliveredAt = shipment.status === 'delivered'
      ? parcels.map((parcel) => parcel.deliveredAt).filter((value): value is string => !!value).sort().at(-1) || null
      : null;
    const aggregate = new Map<string, PurchaseShipment['allocations'][number]>();
    for (const parcel of parcels) for (const allocation of parcel.allocations) {
      const existing = aggregate.get(allocation.stockItemId);
      if (existing) {
        existing.quantity += allocation.quantity;
        existing.allocatedCents += allocation.allocatedCents;
        existing.allocationWeight += allocation.allocationWeight;
        if (existing.allocationBasis !== allocation.allocationBasis) existing.allocationBasis = 'mixed';
      } else aggregate.set(allocation.stockItemId, { ...allocation });
    }
    shipment.allocations = [...aggregate.values()];
  }


  async listSupplierInvoices(supplierId: string): Promise<SupplierInvoice[]> {
    return JSON.parse(JSON.stringify(this.supplierInvoices.filter((invoice) => invoice.supplierId === supplierId).sort((a, b) => b.invoiceDate.localeCompare(a.invoiceDate))));
  }

  async listSupplierPaymentBatches(supplierId: string): Promise<SupplierPaymentBatch[]> {
    return JSON.parse(JSON.stringify(this.supplierPaymentBatches.filter((batch) => batch.supplierId === supplierId).sort((a, b) => b.date.localeCompare(a.date))));
  }

  async createSupplierPaymentBatch(supplierId: string, input: SupplierPaymentBatchInput, idempotencyKey: string): Promise<SupplierPaymentBatch> {
    const key = idempotencyKey.trim();
    if (!key || key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key)) throw new ApiError(400, 'VALIDATION_FAILED', 'A valid Idempotency-Key is required');
    const normalized = { ...input, date: input.date.trim(), method: input.method, reference: input.reference.trim(), notes: input.notes.trim(),
      allocations: input.allocations.map((item) => ({ supplierInvoiceId: item.supplierInvoiceId.trim(), amountCents: item.amountCents })) };
    const fingerprint = JSON.stringify({ supplierId, input: normalized });
    const previous = this.supplierPaymentBatchIdempotency.get(key);
    if (previous) {
      if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This key was used for a different supplier payment batch');
      const existing = this.supplierPaymentBatches.find((batch) => batch.id === previous.batchId);
      if (!existing) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'Original supplier payment batch no longer exists');
      return JSON.parse(JSON.stringify(existing));
    }
    if (!/^\d{4}-\d{2}-\d{2}$/.test(normalized.date) || !['Cash', 'EFT', 'Card', 'SnapScan', 'Zapper', 'Other'].includes(normalized.method)) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'A valid date and payment method are required');
    }
    if (normalized.allocations.length < 2 || normalized.allocations.length > 100) throw new ApiError(422, 'VALIDATION_FAILED', 'Choose at least two invoices (maximum 100)');
    const seen = new Set<string>();
    const resolved = normalized.allocations.map((allocation) => {
      if (seen.has(allocation.supplierInvoiceId)) throw new ApiError(422, 'VALIDATION_FAILED', 'Each supplier invoice may appear only once');
      seen.add(allocation.supplierInvoiceId);
      if (!Number.isSafeInteger(allocation.amountCents) || allocation.amountCents <= 0) throw new ApiError(422, 'VALIDATION_FAILED', 'Every allocation must be a positive amount');
      const invoice = this.supplierInvoices.find((item) => item.id === allocation.supplierInvoiceId);
      if (!invoice) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice not found');
      if (invoice.supplierId !== supplierId) throw new ApiError(409, 'SUPPLIER_PAYMENT_INVOICE_MISMATCH', 'Every invoice must belong to the selected supplier');
      if ((invoice.status !== 'unpaid' && invoice.status !== 'partially_paid') || invoice.balanceCents <= 0) throw new ApiError(409, 'SUPPLIER_INVOICE_NOT_ALLOCATABLE', 'Voided or settled invoices cannot receive another payment allocation');
      if (allocation.amountCents > invoice.balanceCents) throw new ApiError(422, 'SUPPLIER_OVERPAYMENT_REJECTED', 'Allocation exceeds the invoice outstanding balance');
      return { allocation, invoice };
    });
    const totalAmountCents = normalized.allocations.reduce((sum, allocation) => sum + allocation.amountCents, 0);
    if (!Number.isSafeInteger(totalAmountCents) || totalAmountCents <= 0) throw new ApiError(422, 'VALIDATION_FAILED', 'Supplier payment batch total is invalid');
    const now = new Date().toISOString();
    const batchId = 'mock-supplier-payment-batch-' + this.nextMockId++;
    const allocations: SupplierPaymentBatch['allocations'] = [];
    for (const { allocation, invoice } of resolved) {
      const paymentId = 'mock-supplier-payment-' + this.nextMockId++;
      const payment: SupplierInvoice['payments'][number] = {
        id: paymentId, supplierInvoiceId: invoice.id, supplierId, date: normalized.date, amountCents: allocation.amountCents,
        method: normalized.method, reference: normalized.reference, notes: normalized.notes, createdAt: now,
        paymentBatchId: batchId, paymentBatchReference: normalized.reference, reversedCents: 0, reversals: [],
      };
      invoice.payments.push(payment);
      invoice.paidCents += allocation.amountCents;
      invoice.balanceCents -= allocation.amountCents;
      const fromStatus = invoice.status;
      invoice.status = invoice.balanceCents === 0 ? 'paid' : 'partially_paid';
      invoice.updatedAt = now;
      invoice.events.push({ id: 'mock-supplier-invoice-event-' + this.nextMockId++, supplierInvoiceId: invoice.id,
        fromStatus, toStatus: invoice.status, note: invoice.status === 'paid' ? 'Invoice fully paid' : 'Payment recorded', occurredAt: now });
      allocations.push({
        id: 'mock-supplier-payment-allocation-' + this.nextMockId++, paymentBatchId: batchId, supplierPaymentId: paymentId,
        supplierInvoiceId: invoice.id, invoiceNumber: invoice.invoiceNumber, purchaseReference: invoice.purchaseReference,
        amountCents: allocation.amountCents, createdAt: now,
      });
    }
    const batch: SupplierPaymentBatch = {
      id: batchId, supplierId, supplierName: resolved[0].invoice.supplierName, date: normalized.date,
      totalAmountCents, method: normalized.method, reference: normalized.reference, notes: normalized.notes,
      status: 'posted', createdAt: now, allocations,
    };
    this.supplierPaymentBatches.push(batch);
    this.supplierPaymentBatchIdempotency.set(key, { fingerprint, batchId });
    return JSON.parse(JSON.stringify(batch));
  }

  async listPurchaseSupplierInvoices(purchaseId: string): Promise<SupplierInvoice[]> {
    if (!this.purchases.some((purchase) => purchase.id === purchaseId)) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    return JSON.parse(JSON.stringify(this.supplierInvoices.filter((invoice) => invoice.purchaseId === purchaseId).sort((a, b) => a.invoiceDate.localeCompare(b.invoiceDate))));
  }

  async createSupplierInvoice(purchaseId: string, input: SupplierInvoiceInput, idempotencyKey: string): Promise<SupplierInvoice> {
    const key = idempotencyKey.trim();
    if (!key || key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key)) throw new ApiError(400, 'VALIDATION_FAILED', 'A valid Idempotency-Key is required');
    const fingerprint = JSON.stringify({ purchaseId, input });
    const previous = this.supplierInvoiceIdempotency.get(key);
    if (previous) {
      if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This key was used for a different supplier invoice');
      const existing = this.supplierInvoices.find((invoice) => invoice.id === previous.invoiceId);
      if (!existing) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'Original supplier invoice no longer exists');
      return JSON.parse(JSON.stringify(existing));
    }
    const purchase = this.purchases.find((item) => item.id === purchaseId);
    if (!purchase) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    if (!['ordered', 'partially_received', 'received'].includes(purchase.status)) throw new ApiError(409, 'PURCHASE_NOT_INVOICEABLE', 'Purchase must be ordered or received');
    const supplier = this.suppliers.find((item) => item.id === purchase.supplierId);
    if (!supplier) throw new ApiError(404, 'NOT_FOUND', 'Supplier not found');
    const number = input.invoiceNumber.trim();
    const total = input.subtotalCents + input.taxCents;
    if (!number || !/^\d{4}-\d{2}-\d{2}$/.test(input.invoiceDate) || !/^\d{4}-\d{2}-\d{2}$/.test(input.dueDate) ||
      input.dueDate < input.invoiceDate || !Number.isSafeInteger(input.subtotalCents) || !Number.isSafeInteger(input.taxCents) || input.subtotalCents < 0 || input.taxCents < 0 || !Number.isSafeInteger(total) || total <= 0) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invoice number, dates and a positive total are required');
    }
    if (this.supplierInvoices.some((invoice) => invoice.supplierId === supplier.id && invoice.invoiceNumber.toLowerCase() === number.toLowerCase())) {
      throw new ApiError(409, 'SUPPLIER_INVOICE_NUMBER_EXISTS', 'This supplier invoice number is already recorded');
    }
    const now = new Date().toISOString();
    const id = 'mock-supplier-invoice-' + Date.now() + '-' + this.nextMockId++;
    const invoice: SupplierInvoice = {
      id, supplierId: supplier.id, supplierName: supplier.name, purchaseId, purchaseReference: purchase.reference,
      invoiceNumber: number, invoiceDate: input.invoiceDate, dueDate: input.dueDate, currency: 'ZAR',
      subtotalCents: input.subtotalCents, taxCents: input.taxCents, totalCents: total, paidCents: 0, creditedCents: 0,
      balanceCents: total, status: 'unpaid', notes: input.notes.trim(), voidReason: '', createdAt: now, updatedAt: now,
      payments: [], creditNotes: [], events: [{ id: 'mock-supplier-invoice-event-' + this.nextMockId++, supplierInvoiceId: id, fromStatus: null, toStatus: 'unpaid', note: 'Invoice recorded', occurredAt: now }],
    };
    this.supplierInvoices.push(invoice);
    this.supplierInvoiceIdempotency.set(key, { fingerprint, invoiceId: id });
    return JSON.parse(JSON.stringify(invoice));
  }

  async getSupplierInvoiceReconciliation(invoiceId: string): Promise<SupplierInvoiceReconciliation> {
    const value = this.supplierInvoiceReconciliations.get(invoiceId);
    if (!value) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice reconciliation not found');
    return JSON.parse(JSON.stringify(value));
  }

  async reconcileSupplierInvoice(invoiceId: string, input: SupplierInvoiceReconciliationInput): Promise<SupplierInvoiceReconciliation> {
    const invoice = this.supplierInvoices.find((item) => item.id === invoiceId);
    if (!invoice) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice not found');
    if (invoice.status === 'voided') throw new ApiError(409, 'SUPPLIER_INVOICE_VOIDED', 'A voided supplier invoice cannot be reconciled');
    const existingReconciliation = this.supplierInvoiceReconciliations.get(invoiceId);
    if (existingReconciliation) {
      const seen = new Set<string>();
      const same = existingReconciliation.lines.length === input.lines.length && input.lines.every((line) => {
        if (seen.has(line.purchaseLineId)) return false;
        seen.add(line.purchaseLineId);
        const stored = existingReconciliation.lines.find((item) => item.purchaseLineId === line.purchaseLineId);
        return stored && stored.description === line.description.trim() && stored.quantity === line.quantity && stored.subtotalCents === line.subtotalCents && stored.taxCents === line.taxCents;
      });
      if (same) return JSON.parse(JSON.stringify(existingReconciliation));
      throw new ApiError(409, 'SUPPLIER_INVOICE_ALREADY_RECONCILED', 'This supplier invoice already has a different immutable line reconciliation');
    }
    if (!input.lines.length || input.lines.length > 100) throw new ApiError(422, 'VALIDATION_FAILED', 'Add between 1 and 100 invoice lines');
    const purchase = this.purchases.find((item) => item.id === invoice.purchaseId);
    if (!purchase) throw new ApiError(404, 'NOT_FOUND', 'Purchase not found');
    const seen = new Set<string>();
    let subtotal = 0; let tax = 0;
    const lines = input.lines.map((line) => {
      const normalizedDescription = line.description.trim();
      const poLine = purchase.lines.find((item) => item.id === line.purchaseLineId);
      if (!poLine) throw new ApiError(404, 'NOT_FOUND', 'Purchase line not found');
      if (seen.has(line.purchaseLineId)) throw new ApiError(422, 'VALIDATION_FAILED', 'A purchase line may appear only once per invoice');
      seen.add(line.purchaseLineId);
      const previouslyBilledQuantity = [...this.supplierInvoiceReconciliations.values()].flatMap((item) => item.lines).filter((item) => item.purchaseLineId === line.purchaseLineId).reduce((sum, item) => sum + item.quantity, 0);
      if (!Number.isInteger(line.quantity) || line.quantity < 1 || line.quantity > poLine.quantityOrdered - previouslyBilledQuantity) throw new ApiError(409, 'SUPPLIER_INVOICE_QUANTITY_EXCEEDED', 'Billed quantity exceeds the purchase order quantity remaining after earlier supplier invoices');
      subtotal += line.subtotalCents; tax += line.taxCents;
      const previousUnreceived = Math.max(0, previouslyBilledQuantity - poLine.quantityReceived);
      const currentUnreceived = Math.max(0, previouslyBilledQuantity + line.quantity - poLine.quantityReceived);
      return {
        ...line, description: normalizedDescription, id: 'mock-reconciliation-line-' + this.nextMockId++,
        orderedQuantity: poLine.quantityOrdered, receivedQuantity: poLine.quantityReceived,
        previouslyBilledQuantity, purchaseUnitCostCents: poLine.unitCostCents,
        unitPriceVarianceCents: line.subtotalCents - poLine.unitCostCents * line.quantity,
        notYetReceivedQuantity: currentUnreceived - previousUnreceived,
      };
    });
    if (subtotal !== invoice.subtotalCents || tax !== invoice.taxCents) throw new ApiError(422, 'VALIDATION_FAILED', 'Invoice lines must reconcile exactly to the supplier invoice header');
    const value: SupplierInvoiceReconciliation = {
      id: 'mock-reconciliation-' + this.nextMockId++, supplierInvoiceId: invoiceId,
      reconciledAt: new Date().toISOString(), lines,
    };
    this.supplierInvoiceReconciliations.set(invoiceId, value);
    return JSON.parse(JSON.stringify(value));
  }

  async addSupplierPayment(invoiceId: string, input: SupplierPaymentInput, idempotencyKey: string): Promise<SupplierInvoice> {
    const key = idempotencyKey.trim();
    if (!key || key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key)) throw new ApiError(400, 'VALIDATION_FAILED', 'A valid Idempotency-Key is required');
    const fingerprint = JSON.stringify({ invoiceId, input });
    const previous = this.supplierPaymentIdempotency.get(key);
    if (previous) {
      if (previous.fingerprint !== fingerprint) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This key was used for a different supplier payment');
      const existing = this.supplierInvoices.find((invoice) => invoice.id === previous.invoiceId);
      if (!existing) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'Original supplier invoice no longer exists');
      return JSON.parse(JSON.stringify(existing));
    }
    const invoice = this.supplierInvoices.find((item) => item.id === invoiceId);
    if (!invoice) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice not found');
    if (invoice.status === 'voided') throw new ApiError(409, 'SUPPLIER_INVOICE_VOIDED', 'Cannot pay a voided supplier invoice');
    if (!/^\d{4}-\d{2}-\d{2}$/.test(input.date) || !Number.isInteger(input.amountCents) || input.amountCents <= 0) throw new ApiError(400, 'VALIDATION_FAILED', 'A valid date and positive amount are required');
    if (!['Cash', 'EFT', 'Card', 'SnapScan', 'Zapper', 'Other'].includes(input.method)) throw new ApiError(400, 'VALIDATION_FAILED', 'Unsupported supplier payment method');
    if (input.amountCents > invoice.balanceCents) throw new ApiError(422, 'SUPPLIER_OVERPAYMENT_REJECTED', 'Payment exceeds the outstanding supplier invoice balance');
    const now = new Date().toISOString();
    const payment: SupplierInvoice['payments'][number] = {
      id: 'mock-supplier-payment-' + Date.now() + '-' + this.nextMockId++, supplierInvoiceId: invoice.id,
      supplierId: invoice.supplierId, date: input.date, amountCents: input.amountCents,
      method: input.method, reference: input.reference.trim(), notes: input.notes.trim(), createdAt: now,
      reversedCents: 0, reversals: [],
    };
    invoice.payments.push(payment);
    invoice.paidCents += payment.amountCents;
    invoice.balanceCents -= payment.amountCents;
    const fromStatus = invoice.status;
    invoice.status = invoice.balanceCents === 0 ? 'paid' : 'partially_paid';
    invoice.updatedAt = now;
    invoice.events.push({
      id: 'mock-supplier-invoice-event-' + this.nextMockId++, supplierInvoiceId: invoice.id,
      fromStatus, toStatus: invoice.status, note: invoice.status === 'paid' ? 'Invoice fully paid' : 'Payment recorded', occurredAt: now,
    });
    this.supplierPaymentIdempotency.set(key, { fingerprint, invoiceId });
    return JSON.parse(JSON.stringify(invoice));
  }



  async createSupplierCreditNote(invoiceId: string, input: SupplierCreditNoteInput, idempotencyKey: string): Promise<SupplierInvoice> {
    const key = idempotencyKey.trim();
    if (!key || key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key)) throw new ApiError(400, 'VALIDATION_FAILED', 'A valid Idempotency-Key is required');
    const normalized = { ...input, creditNoteNumber: input.creditNoteNumber.trim(), reason: input.reason.trim() };
    const total = normalized.subtotalCents + normalized.taxCents;
    if (!normalized.creditNoteNumber || normalized.creditNoteNumber.length > 100 || !/^\d{4}-\d{2}-\d{2}$/.test(normalized.creditDate) ||
      !Number.isSafeInteger(normalized.subtotalCents) || !Number.isSafeInteger(normalized.taxCents) ||
      normalized.subtotalCents < 0 || normalized.taxCents < 0 || !Number.isSafeInteger(total) || total <= 0 ||
      !normalized.reason || normalized.reason.length > 1000) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'A valid credit note number, date, positive total and reason are required');
    }
    const fingerprint = JSON.stringify({ invoiceId, input: normalized });
    const previous = this.supplierCreditNoteIdempotency.get(key);
    if (previous) {
      if (previous.fingerprint !== fingerprint || previous.invoiceId !== invoiceId) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This key was used for a different supplier credit note');
      const existing = this.supplierInvoices.find((item) => item.id === invoiceId);
      if (!existing) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'Original supplier invoice no longer exists');
      return JSON.parse(JSON.stringify(existing));
    }
    const invoice = this.supplierInvoices.find((item) => item.id === invoiceId);
    if (!invoice) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice not found');
    if (invoice.status === 'voided' || invoice.balanceCents <= 0) throw new ApiError(409, 'SUPPLIER_INVOICE_NOT_CREDITABLE', 'Only invoices with an outstanding balance can receive a credit note');
    if (total > invoice.balanceCents) throw new ApiError(422, 'SUPPLIER_CREDIT_NOTE_EXCEEDS_BALANCE', 'Credit note exceeds the outstanding invoice balance');
    if (this.supplierInvoices.some((item) => item.supplierId === invoice.supplierId && item.creditNotes.some((note) => note.creditNoteNumber.toLowerCase() === normalized.creditNoteNumber.toLowerCase()))) {
      throw new ApiError(409, 'SUPPLIER_CREDIT_NOTE_NUMBER_EXISTS', 'This supplier credit note number is already recorded');
    }
    const now = new Date().toISOString();
    const credit: SupplierCreditNote = {
      id: 'mock-supplier-credit-note-' + this.nextMockId++, supplierInvoiceId: invoice.id, supplierId: invoice.supplierId,
      purchaseId: invoice.purchaseId, creditNoteNumber: normalized.creditNoteNumber, creditDate: normalized.creditDate,
      subtotalCents: normalized.subtotalCents, taxCents: normalized.taxCents, totalCents: total, reason: normalized.reason, createdAt: now,
    };
    const fromStatus = invoice.status;
    invoice.creditNotes.push(credit);
    invoice.creditedCents += total;
    invoice.balanceCents = invoice.totalCents - invoice.paidCents - invoice.creditedCents;
    invoice.status = invoice.balanceCents === 0 ? 'paid' : invoice.paidCents > 0 ? 'partially_paid' : 'unpaid';
    invoice.updatedAt = now;
    invoice.events.push({ id: 'mock-supplier-invoice-event-' + this.nextMockId++, supplierInvoiceId: invoice.id, fromStatus, toStatus: invoice.status, note: 'Supplier credit note recorded: ' + normalized.creditNoteNumber, occurredAt: now });
    this.supplierCreditNoteIdempotency.set(key, { fingerprint, invoiceId });
    return JSON.parse(JSON.stringify(invoice));
  }

  async listSupplierReturns(): Promise<SupplierReturn[]> {
    return JSON.parse(JSON.stringify(this.supplierReturns));
  }

  async createSupplierReturn(input: SupplierReturnInput, idempotencyKey: string): Promise<SupplierReturn> {
    await this.listStockReservations();
    const key=idempotencyKey.trim();
    if(!key||key!==idempotencyKey||!/^[A-Za-z0-9._:-]{8,128}$/.test(key)) throw new ApiError(400,'VALIDATION_FAILED','A valid Idempotency-Key is required');
    const normalized={...input,stockItemId:input.stockItemId.trim(),supplierInvoiceId:input.supplierInvoiceId?.trim()||'',reason:input.reason.trim()};
    if(!normalized.stockItemId||!Number.isInteger(normalized.quantity)||normalized.quantity<1||!normalized.reason||normalized.reason.length>1000) throw new ApiError(400,'VALIDATION_FAILED','A stock item, positive quantity and reason are required');
    const fingerprint=JSON.stringify(normalized);
    const previous=this.supplierReturnIdempotency.get(key);
    if(previous){if(previous.fingerprint!==fingerprint)throw new ApiError(409,'IDEMPOTENCY_KEY_REUSED','This key was used for a different supplier return');const existing=this.supplierReturns.find(r=>r.id===previous.returnId);if(!existing)throw new ApiError(409,'IDEMPOTENCY_TARGET_DELETED','Original return no longer exists');return JSON.parse(JSON.stringify(existing));}
    const item=this.stockItems.find(row=>row.id===normalized.stockItemId);
    if(!item||item.source!=='purchase'||!item.supplierId)throw new ApiError(400,'VALIDATION_FAILED','Only supplier-purchased stock can be returned');
    if(normalized.supplierInvoiceId){const invoice=this.supplierInvoices.find(row=>row.id===normalized.supplierInvoiceId);if(!invoice||invoice.supplierId!==item.supplierId||invoice.status==='voided')throw new ApiError(400,'VALIDATION_FAILED','Supplier invoice does not match the stock supplier');}
    const supplier=this.suppliers.find(row=>row.id===item.supplierId);
    const expectedCreditCents=item.unitCostCents*normalized.quantity+(item.quantityReceived>0?Math.round(item.courierAllocatedCents*normalized.quantity/item.quantityReceived):0);
    const now=new Date().toISOString();
    const serials=item.serialTrackingEnabled?this.stockSerials.filter((serial)=>serial.stockItemId===item.id&&serial.status==='available').sort((a,b)=>a.createdAt.localeCompare(b.createdAt)||a.serialNumber.localeCompare(b.serialNumber)).slice(0,normalized.quantity):[];
    if(item.serialTrackingEnabled&&serials.length!==normalized.quantity)throw new ApiError(409,'INSUFFICIENT_SERIALS','Not enough available serial-tracked units to return this quantity');
    const blockedSerials=serials.filter((serial)=>['open','in_repair','failed','replaced'].includes(serial.warrantyStatus)).length;
    if(normalized.quantity-blockedSerials>item.quantityAvailable)throw new ApiError(409,'INSUFFICIENT_AVAILABLE_STOCK','Return quantity exceeds unallocated stock');
    const value:SupplierReturn={id:'mock-stock-return-'+this.nextMockId++,stockItemId:item.id,stockItemDescription:item.description,supplierId:item.supplierId,supplierName:supplier?.name||item.supplier,supplierInvoiceId:normalized.supplierInvoiceId||null,quantity:normalized.quantity,expectedCreditCents,reason:normalized.reason,status:'requested',creditNoteId:null,creditNoteNumber:null,creditAmountCents:0,createdAt:now,updatedAt:now,events:[{id:'mock-return-event-'+this.nextMockId++,fromStatus:null,toStatus:'requested',note:'Return requested: '+normalized.reason,occurredAt:now}]};
    item.quantityAvailable-=item.serialTrackingEnabled?normalized.quantity-blockedSerials:normalized.quantity;
    if(item.serialTrackingEnabled){this.stockReturnSerials.set(value.id,serials.map((serial)=>serial.id));for(const serial of serials){serial.status='return_reserved';serial.updatedAt=now;serial.events.push({id:'mock-serial-event-'+this.nextMockId++,eventType:'supplier_return_reserved',fromStatus:'available',toStatus:'return_reserved',fromWarrantyStatus:serial.warrantyStatus,toWarrantyStatus:serial.warrantyStatus,note:'Reserved for supplier return',relatedSerialId:null,occurredAt:now});}}
    this.supplierReturns.unshift(value);
    this.supplierReturnIdempotency.set(key,{fingerprint,returnId:value.id});
    return JSON.parse(JSON.stringify(value));
  }

  async setSupplierReturnStatus(id:string,status:SupplierReturnStatus,note:string):Promise<SupplierReturn>{
    const value=this.supplierReturns.find(row=>row.id===id);
    if(!value)throw new ApiError(404,'NOT_FOUND','Supplier return not found');
    const allowed:Record<SupplierReturnStatus,SupplierReturnStatus[]>={requested:['approved','cancelled'],approved:['dispatched','cancelled'],dispatched:['accepted','rejected'],accepted:['credited','rejected'],credited:[],rejected:[],cancelled:[]};
    if(!allowed[value.status].includes(status)||!note.trim()||note.trim().length>1000)throw new ApiError(409,'INVALID_RETURN_TRANSITION','Invalid supplier return status transition or missing note');
    const dispatch=this.supplierReturnDispatches.find(row=>row.supplierReturnId===id);
    if(status==='dispatched'&&(!dispatch||!['collected','in_transit','delivered','exception'].includes(dispatch.status)))throw new ApiError(409,'COURIER_DISPATCH_REQUIRED','Record courier collection before marking the return dispatched');
    if((status==='accepted'||status==='rejected')&&dispatch?.status!=='delivered')throw new ApiError(409,'RETURN_NOT_DELIVERED','Supplier acceptance or rejection requires confirmed courier delivery');
    if(status==='cancelled'&&dispatch?.status==='booked')throw new ApiError(409,'CANCEL_DISPATCH_FIRST','Cancel the booked courier dispatch first');
    const previous=value.status;
    const item=this.stockItems.find(row=>row.id===value.stockItemId);
    if(!item)throw new ApiError(404,'NOT_FOUND','Stock item not found');
    if(status==='dispatched')item.quantityReceived-=value.quantity;
    const returnSerials=(this.stockReturnSerials.get(id)||[]).map((serialId)=>this.stockSerials.find((serial)=>serial.id===serialId)).filter((serial):serial is StockSerial=>Boolean(serial));
    const usableReturnQuantity=item.serialTrackingEnabled?returnSerials.filter((serial)=>!['open','in_repair','failed','replaced'].includes(serial.warrantyStatus)).length:value.quantity;
    if(status==='rejected'&&['dispatched','accepted'].includes(previous)){item.quantityReceived+=value.quantity;item.quantityAvailable+=usableReturnQuantity;}
    if(status==='cancelled')item.quantityAvailable+=usableReturnQuantity;
    const now=new Date().toISOString();value.status=status;value.updatedAt=now;
    const target=status==='dispatched'?'returned':status==='cancelled'||status==='rejected'?'available':null;
    if(target){const eventType=status==='dispatched'?'supplier_return_dispatched':status==='cancelled'?'supplier_return_cancelled':'supplier_return_rejected';for(const serialId of this.stockReturnSerials.get(id)||[]){const serial=this.stockSerials.find((entry)=>entry.id===serialId);if(!serial)continue;const fromStatus=serial.status;serial.status=target;serial.updatedAt=now;serial.events.push({id:'mock-serial-event-'+this.nextMockId++,eventType,fromStatus,toStatus:target,fromWarrantyStatus:serial.warrantyStatus,toWarrantyStatus:serial.warrantyStatus,note:'Supplier return '+status+': '+note.trim(),relatedSerialId:null,occurredAt:now});}}
    value.events.push({id:'mock-return-event-'+this.nextMockId++,fromStatus:previous,toStatus:status,note:note.trim(),occurredAt:now});
    return JSON.parse(JSON.stringify(value));
  }

  async linkSupplierReturnCreditNote(id:string,input:SupplierReturnCreditInput):Promise<SupplierReturn>{
    const value=this.supplierReturns.find(row=>row.id===id);
    if(!value)throw new ApiError(404,'NOT_FOUND','Supplier return not found');
    if(value.status!=='accepted')throw new ApiError(409,'RETURN_NOT_ACCEPTED','Supplier must accept the return before linking a credit note');
    if(!Number.isSafeInteger(input.amountCents)||input.amountCents<=0||input.amountCents>value.expectedCreditCents)throw new ApiError(400,'VALIDATION_FAILED','Credit amount exceeds expected return value');
    const note=this.supplierInvoices.flatMap(invoice=>invoice.creditNotes).find(row=>row.id===input.creditNoteId);
    if(!note||note.supplierId!==value.supplierId||(value.supplierInvoiceId&&note.supplierInvoiceId!==value.supplierInvoiceId)||this.supplierReturns.some(row=>row.creditNoteId===note.id))throw new ApiError(409,'RETURN_CREDIT_MISMATCH','Credit note does not match this return or is already linked');
    value.creditNoteId=note.id;value.creditNoteNumber=note.creditNoteNumber;value.creditAmountCents=input.amountCents;
    const previous=value.status;value.status='credited';value.updatedAt=new Date().toISOString();
    value.events.push({id:'mock-return-event-'+this.nextMockId++,fromStatus:previous,toStatus:'credited',note:'Supplier credit note linked',occurredAt:value.updatedAt});
    return JSON.parse(JSON.stringify(value));
  }

  async listSupplierReturnDispatches():Promise<SupplierReturnDispatch[]>{
    return JSON.parse(JSON.stringify(this.supplierReturnDispatches));
  }

  async createSupplierReturnDispatch(returnId:string,input:SupplierReturnDispatchInput,idempotencyKey:string):Promise<SupplierReturnDispatch>{
    const key=idempotencyKey.trim();
    if(!key||key!==idempotencyKey||!/^[A-Za-z0-9._:-]{8,128}$/.test(key))throw new ApiError(400,'VALIDATION_FAILED','A valid courier dispatch idempotency key is required');
    const normalized={courierId:input.courierId.trim(),courierServiceId:input.courierServiceId?.trim()||'',waybill:input.waybill.trim(),expectedDeliveryAt:input.expectedDeliveryAt||'',notes:(input.notes||'').trim()};
    if(!normalized.courierId||!normalized.waybill||normalized.waybill.length>160||normalized.notes.length>1000)throw new ApiError(400,'VALIDATION_FAILED','An active courier and waybill are required');
    const fingerprint=JSON.stringify({returnId,...normalized});
    const previous=this.supplierReturnDispatchIdempotency.get(key);
    if(previous){if(previous.fingerprint!==fingerprint)throw new ApiError(409,'IDEMPOTENCY_KEY_REUSED','This key was used for a different courier dispatch');const found=this.supplierReturnDispatches.find(row=>row.id===previous.dispatchId);if(!found)throw new ApiError(409,'IDEMPOTENCY_TARGET_DELETED','Original dispatch no longer exists');return JSON.parse(JSON.stringify(found));}
    const supplierReturn=this.supplierReturns.find(row=>row.id===returnId);
    if(!supplierReturn)throw new ApiError(404,'NOT_FOUND','Supplier return not found');
    if(supplierReturn.status!=='approved')throw new ApiError(409,'RETURN_NOT_APPROVED','Approve the supplier return before booking a courier');
    if(this.supplierReturnDispatches.some(row=>row.supplierReturnId===returnId))throw new ApiError(409,'DISPATCH_ALREADY_EXISTS','A courier dispatch already exists for this return');
    const courier=this.couriers.find(row=>row.id===normalized.courierId&&!row.archivedAt);
    if(!courier)throw new ApiError(400,'VALIDATION_FAILED','Choose an active courier');
    const service=normalized.courierServiceId?courier.services.find(row=>row.id===normalized.courierServiceId&&!row.archivedAt):undefined;
    if(normalized.courierServiceId&&!service)throw new ApiError(400,'VALIDATION_FAILED','Courier service does not belong to the selected active courier');
    if(this.supplierReturnDispatches.some(row=>row.courierId===courier.id&&row.waybill.toLowerCase()===normalized.waybill.toLowerCase()))throw new ApiError(409,'WAYBILL_ALREADY_USED','This waybill is already assigned to another supplier return');
    const now=new Date().toISOString();
    const value:SupplierReturnDispatch={id:'mock-supplier-return-dispatch-'+this.nextMockId++,supplierReturnId:returnId,courierId:courier.id,courierName:courier.name,courierServiceId:service?.id||null,courierServiceName:service?.name||null,waybill:normalized.waybill,status:'booked',bookedAt:now,dispatchedAt:null,expectedDeliveryAt:normalized.expectedDeliveryAt||null,deliveredAt:null,notes:normalized.notes,createdAt:now,updatedAt:now,events:[{id:'mock-supplier-return-dispatch-event-'+this.nextMockId++,fromStatus:null,toStatus:'booked',note:'Courier dispatch booked: '+normalized.waybill,occurredAt:now}],proofs:[]};
    this.supplierReturnDispatches.unshift(value);
    this.supplierReturnDispatchIdempotency.set(key,{fingerprint,dispatchId:value.id});
    return JSON.parse(JSON.stringify(value));
  }

  async setSupplierReturnDispatchStatus(id:string,status:SupplierReturnDispatchStatus,note:string):Promise<SupplierReturnDispatch>{
    const value=this.supplierReturnDispatches.find(row=>row.id===id);
    if(!value)throw new ApiError(404,'NOT_FOUND','Supplier return dispatch not found');
    const normalizedNote=note.trim();
    if(value.status===status){const previous=value.events[value.events.length-1];if(previous?.note===normalizedNote)return JSON.parse(JSON.stringify(value));throw new ApiError(409,'INVALID_DISPATCH_TRANSITION','Dispatch is already in this status with a different note');}
    const allowed:Record<SupplierReturnDispatchStatus,SupplierReturnDispatchStatus[]>={booked:['collected','cancelled'],collected:['in_transit','delivered','exception'],in_transit:['delivered','exception'],delivered:[],exception:['in_transit','delivered'],cancelled:[]};
    if(!allowed[value.status].includes(status)||!normalizedNote||normalizedNote.length>1000)throw new ApiError(409,'INVALID_DISPATCH_TRANSITION','Invalid courier dispatch transition or missing note');
    const previous=value.status;
    const now=new Date().toISOString();
    value.status=status;value.updatedAt=now;
    if(status==='collected'){value.dispatchedAt=now;await this.setSupplierReturnStatus(value.supplierReturnId,'dispatched','Courier collected return: '+note.trim());}
    if(status==='delivered')value.deliveredAt=now;
    if(status==='cancelled')await this.setSupplierReturnStatus(value.supplierReturnId,'cancelled','Courier dispatch cancelled: '+note.trim());
    value.events.push({id:'mock-supplier-return-dispatch-event-'+this.nextMockId++,fromStatus:previous,toStatus:status,note:note.trim(),occurredAt:now});
    return JSON.parse(JSON.stringify(value));
  }

  async uploadSupplierReturnDispatchProof(id:string,proofType:SupplierReturnDispatchProofType,file:File):Promise<SupplierReturnDispatchProof>{
    const dispatch=this.supplierReturnDispatches.find(row=>row.id===id);
    if(!dispatch)throw new ApiError(404,'NOT_FOUND','Supplier return dispatch not found');
    if(proofType!=='dispatch'&&proofType!=='receipt'||proofType==='receipt'&&dispatch.status!=='delivered'||dispatch.status==='cancelled')throw new ApiError(409,'INVALID_PROOF_STAGE','This proof cannot be added at the current dispatch stage');
    if(file.size<1||file.size>10*1024*1024)throw new ApiError(413,'UPLOAD_TOO_LARGE','Proof files must be between 1 byte and 10 MB');
    const accepted:Record<string,string>={'application/pdf':'.pdf','image/png':'.png','image/jpeg':'.jpg','image/webp':'.webp'};
    if(!accepted[file.type])throw new ApiError(415,'UNSUPPORTED_MEDIA_TYPE','Only PDF, PNG, JPEG and WebP proofs are accepted');
    const bytes=await file.arrayBuffer();
    const digest=await crypto.subtle.digest('SHA-256',bytes);
    const hash=Array.from(new Uint8Array(digest)).map(value=>value.toString(16).padStart(2,'0')).join('');
    const duplicate=dispatch.proofs.find(proof=>proof.proofType===proofType&&proof.sha256===hash);
    if(duplicate)return JSON.parse(JSON.stringify(duplicate));
    const proof:SupplierReturnDispatchProof={id:'mock-supplier-return-proof-'+this.nextMockId++,dispatchId:id,proofType,originalFilename:file.name,mimeType:file.type,sizeBytes:file.size,sha256:hash,uploadedAt:new Date().toISOString()};
    dispatch.proofs.unshift(proof);this.supplierReturnDispatchProofFiles.set(proof.id,file);
    return JSON.parse(JSON.stringify(proof));
  }

  async downloadSupplierReturnDispatchProof(id:string):Promise<Blob>{
    const file=this.supplierReturnDispatchProofFiles.get(id);
    if(!file)throw new ApiError(404,'NOT_FOUND','Supplier return dispatch proof not found');
    return file;
  }

  async reverseSupplierPayment(invoiceId: string, paymentId: string, input: SupplierPaymentReversalInput, idempotencyKey: string): Promise<SupplierInvoice> {
    const key = idempotencyKey.trim();
    if (!key || key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key)) throw new ApiError(400, 'VALIDATION_FAILED', 'A valid Idempotency-Key is required');
    const normalized = { ...input, reason: input.reason.trim() };
    if (!/^\d{4}-\d{2}-\d{2}$/.test(normalized.date) || !Number.isSafeInteger(normalized.amountCents) || normalized.amountCents <= 0 || !normalized.reason || normalized.reason.length > 1000) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'A valid reversal date, positive amount and reason are required');
    }
    const fingerprint = JSON.stringify({ invoiceId, paymentId, input: normalized });
    const previous = this.supplierPaymentReversalIdempotency.get(key);
    if (previous) {
      if (previous.fingerprint !== fingerprint || previous.invoiceId !== invoiceId) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This key was used for a different supplier payment reversal');
      const existing = this.supplierInvoices.find((item) => item.id === invoiceId);
      if (!existing) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'Original supplier invoice no longer exists');
      return JSON.parse(JSON.stringify(existing));
    }
    const invoice = this.supplierInvoices.find((item) => item.id === invoiceId);
    if (!invoice) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice not found');
    if (invoice.status === 'voided') throw new ApiError(409, 'SUPPLIER_INVOICE_VOIDED', 'A voided supplier invoice cannot have payment reversals');
    const payment = invoice.payments.find((item) => item.id === paymentId);
    if (!payment) throw new ApiError(404, 'NOT_FOUND', 'Supplier payment not found');
    const remaining = payment.amountCents - payment.reversedCents;
    if (normalized.amountCents > remaining) throw new ApiError(422, 'SUPPLIER_PAYMENT_REVERSAL_EXCEEDS_REMAINDER', 'Reversal exceeds the unreversed payment amount');
    const now = new Date().toISOString();
    const reversal: SupplierPaymentReversal = {
      id: 'mock-supplier-payment-reversal-' + this.nextMockId++, supplierPaymentId: payment.id,
      supplierInvoiceId: invoice.id, supplierId: invoice.supplierId, date: normalized.date,
      amountCents: normalized.amountCents, reason: normalized.reason, createdAt: now,
    };
    const fromStatus = invoice.status;
    payment.reversedCents += reversal.amountCents;
    payment.reversals.push(reversal);
    invoice.paidCents -= reversal.amountCents;
    invoice.balanceCents = invoice.totalCents - invoice.paidCents - invoice.creditedCents;
    invoice.status = invoice.balanceCents === 0 ? 'paid' : invoice.paidCents > 0 ? 'partially_paid' : 'unpaid';
    invoice.updatedAt = now;
    invoice.events.push({ id: 'mock-supplier-invoice-event-' + this.nextMockId++, supplierInvoiceId: invoice.id, fromStatus, toStatus: invoice.status, note: 'Payment reversed: ' + normalized.reason, occurredAt: now });
    this.supplierPaymentReversalIdempotency.set(key, { fingerprint, invoiceId });
    return JSON.parse(JSON.stringify(invoice));
  }

  async voidSupplierInvoice(invoiceId: string, reason: string): Promise<SupplierInvoice> {
    const invoice = this.supplierInvoices.find((item) => item.id === invoiceId);
    if (!invoice) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice not found');
    const note = reason.trim();
    if (!note || note.length > 1000) throw new ApiError(400, 'VALIDATION_FAILED', 'A reason is required');
    if (invoice.status === 'voided') {
      if (invoice.voidReason === note) return JSON.parse(JSON.stringify(invoice));
      throw new ApiError(409, 'SUPPLIER_INVOICE_NOT_VOIDABLE', 'Supplier invoice is already voided for a different reason');
    }
    if (invoice.status !== 'unpaid' || invoice.paidCents !== 0 || invoice.creditedCents !== 0) throw new ApiError(409, 'SUPPLIER_INVOICE_NOT_VOIDABLE', 'Only unpaid supplier invoices can be voided');
    const now = new Date().toISOString();
    invoice.status = 'voided';
    invoice.voidReason = note;
    invoice.updatedAt = now;
    invoice.events.push({ id: 'mock-supplier-invoice-event-' + this.nextMockId++, supplierInvoiceId: invoice.id, fromStatus: 'unpaid', toStatus: 'voided', note, occurredAt: now });
    return JSON.parse(JSON.stringify(invoice));
  }


  private async validateSupplierAttachmentFile(file: File): Promise<string> {
    const allowed: Record<string, string> = {
      '.pdf': 'application/pdf', '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.webp': 'image/webp',
    };
    const extension = file.name.slice(file.name.lastIndexOf('.')).toLowerCase();
    if (!file.name || file.name.length > 180 || file.name.includes('..') || /[\\/]/.test(file.name)) throw new ApiError(400, 'INVALID_FILENAME', 'Filename must not contain path components');
    if (file.size <= 0) throw new ApiError(400, 'EMPTY_FILE', 'Uploaded file is empty');
    if (file.size > 10 * 1024 * 1024) throw new ApiError(413, 'UPLOAD_TOO_LARGE', 'Upload exceeds the 10 MB file limit');
    if (!allowed[extension] || file.type !== allowed[extension]) throw new ApiError(415, 'UNSUPPORTED_MEDIA_TYPE', 'Only matching PDF, PNG, JPEG and WebP files are accepted');
    const digest = await crypto.subtle.digest('SHA-256', await file.arrayBuffer());
    return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, '0')).join('');
  }

  async listSupplierInvoiceDocuments(invoiceId: string): Promise<SupplierInvoiceDocument[]> {
    if (!this.supplierInvoices.some((invoice) => invoice.id === invoiceId)) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice not found');
    return JSON.parse(JSON.stringify(this.supplierInvoiceDocuments.filter((item) => item.supplierInvoiceId === invoiceId)));
  }

  async uploadSupplierInvoiceDocument(invoiceId: string, file: File): Promise<SupplierInvoiceDocument> {
    const invoice = this.supplierInvoices.find((item) => item.id === invoiceId);
    if (!invoice) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice not found');
    const sha256 = await this.validateSupplierAttachmentFile(file);
    const existing = this.supplierInvoiceDocuments.find((item) => item.supplierInvoiceId === invoiceId && item.sha256 === sha256 && item.sizeBytes === file.size);
    if (existing && this.supplierAttachmentFiles.has(existing.id)) return JSON.parse(JSON.stringify(existing));
    const id = 'mock-supplier-invoice-document-' + this.nextMockId++;
    const item: SupplierInvoiceDocument = {
      id, supplierInvoiceId: invoice.id, supplierId: invoice.supplierId, purchaseId: invoice.purchaseId,
      originalFilename: file.name, mimeType: file.type, sizeBytes: file.size, sha256, uploadedAt: new Date().toISOString(),
    };
    this.supplierInvoiceDocuments.push(item);
    this.supplierAttachmentFiles.set(id, file.slice(0, file.size, file.type));
    return JSON.parse(JSON.stringify(item));
  }

  async downloadSupplierInvoiceDocument(documentId: string): Promise<Blob> {
    const file = this.supplierAttachmentFiles.get(documentId);
    if (!file) throw new ApiError(404, 'NOT_FOUND', 'Supplier invoice document not found');
    return file.slice(0, file.size, file.type);
  }

  async listSupplierPaymentProofs(invoiceId: string, paymentId: string): Promise<SupplierPaymentProof[]> {
    const invoice = this.supplierInvoices.find((item) => item.id === invoiceId);
    if (!invoice || !invoice.payments.some((payment) => payment.id === paymentId)) throw new ApiError(404, 'NOT_FOUND', 'Supplier payment not found');
    return JSON.parse(JSON.stringify(this.supplierPaymentProofs.filter((item) => item.supplierPaymentId === paymentId)));
  }

  async uploadSupplierPaymentProof(invoiceId: string, paymentId: string, file: File): Promise<SupplierPaymentProof> {
    const invoice = this.supplierInvoices.find((item) => item.id === invoiceId);
    const payment = invoice?.payments.find((item) => item.id === paymentId);
    if (!invoice || !payment) throw new ApiError(404, 'NOT_FOUND', 'Supplier payment not found');
    const sha256 = await this.validateSupplierAttachmentFile(file);
    const existing = this.supplierPaymentProofs.find((item) => item.supplierPaymentId === paymentId && item.sha256 === sha256 && item.sizeBytes === file.size);
    if (existing && this.supplierAttachmentFiles.has(existing.id)) return JSON.parse(JSON.stringify(existing));
    const id = 'mock-supplier-payment-proof-' + this.nextMockId++;
    const item: SupplierPaymentProof = {
      id, supplierPaymentId: payment.id, supplierInvoiceId: invoice.id, supplierId: invoice.supplierId, purchaseId: invoice.purchaseId,
      originalFilename: file.name, mimeType: file.type, sizeBytes: file.size, sha256, uploadedAt: new Date().toISOString(),
    };
    this.supplierPaymentProofs.push(item);
    this.supplierAttachmentFiles.set(id, file.slice(0, file.size, file.type));
    return JSON.parse(JSON.stringify(item));
  }

  async downloadSupplierPaymentProof(proofId: string): Promise<Blob> {
    const file = this.supplierAttachmentFiles.get(proofId);
    if (!file) throw new ApiError(404, 'NOT_FOUND', 'Supplier payment proof not found');
    return file.slice(0, file.size, file.type);
  }

  async listServices(includeInactive = false): Promise<CatalogueService[]> {
    return JSON.parse(JSON.stringify(includeInactive ? this.services : this.services.filter((service) => service.active)));
  }

  async listServiceCategories(): Promise<ServiceCategory[]> {
    return JSON.parse(JSON.stringify(this.serviceCategories));
  }

  async listServiceUsage(): Promise<ServiceUsage[]> {
    const counts = new Map<string, { count: number; lastUsedAt: string }>();
    for (const document of this.documents) for (const line of document.lines) {
      if (!line.serviceId) continue;
      const current = counts.get(line.serviceId) || { count: 0, lastUsedAt: document.updatedAt };
      current.count += 1;
      if (document.updatedAt > current.lastUsedAt) current.lastUsedAt = document.updatedAt;
      counts.set(line.serviceId, current);
    }
    return this.services.filter((service) => counts.has(service.id)).map((service) => ({ serviceId: service.id, ...counts.get(service.id)! })).sort((a, b) => b.count - a.count || b.lastUsedAt.localeCompare(a.lastUsedAt)).slice(0, 8);
  }

  async createService(input: CreateCatalogueServiceInput): Promise<CatalogueService> {
    const code = input.code.trim().toUpperCase();
    if (!/^[A-Z0-9]+(?:-[A-Z0-9]+)*$/.test(code) || this.services.some((service) => service.code === code)) {
      throw new ApiError(409, 'SERVICE_CODE_EXISTS', 'Service code is invalid or already exists');
    }
    if (!input.name.trim() || !this.serviceCategories.some((category) => category.key === input.category)) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Service name and category are required');
    }
    if ((input.priceBasis === 'custom' && input.priceCents !== null) || (input.priceBasis !== 'custom' && (input.priceCents === null || input.priceCents < 0))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Price does not match the selected price basis');
    }
    const now = new Date().toISOString();
    const created: CatalogueService = { ...input, code, id: 'mock-service-' + Date.now() + '-' + this.nextMockId++, active: true, createdAt: now, updatedAt: now };
    this.services.push(created);
    if (created.priceCents !== null) this.servicePriceHistory.set(created.id, [{ id: 'mock-price-history-' + Date.now(), priceBasis: created.priceBasis, priceCents: created.priceCents, changedAt: now, note: 'initial catalogue entry' }]);
    return JSON.parse(JSON.stringify(created));
  }

  async createServiceCategory(input: ServiceCategory): Promise<ServiceCategory> {
    const key = input.key.trim();
    if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(key) || this.serviceCategories.some((category) => category.key === key)) {
      throw new ApiError(409, 'CATEGORY_EXISTS', 'Category key is invalid or already exists');
    }
    if (!input.label.trim()) throw new ApiError(400, 'VALIDATION_FAILED', 'Category label is required');
    const created = { ...input, key, label: input.label.trim() };
    this.serviceCategories.push(created);
    return { ...created };
  }

  async updateServiceCategory(key: string, input: ServiceCategoryUpdateInput): Promise<ServiceCategory> {
    const index = this.serviceCategories.findIndex((category) => category.key === key);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', 'Category not found');
    if (!input.label.trim()) throw new ApiError(400, 'VALIDATION_FAILED', 'Category label is required');
    this.serviceCategories[index] = { ...this.serviceCategories[index], label: input.label.trim(), sortOrder: input.sortOrder };
    return { ...this.serviceCategories[index] };
  }

  async deleteServiceCategory(key: string): Promise<void> {
    if (this.services.some((service) => service.category === key)) throw new ApiError(409, 'CATEGORY_IN_USE', 'This category is used by catalogue services');
    const index = this.serviceCategories.findIndex((category) => category.key === key);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', 'Category not found');
    this.serviceCategories.splice(index, 1);
  }
  async updateService(id: string, input: UpdateCatalogueServiceInput): Promise<CatalogueService> {
    const index = this.services.findIndex((service) => service.id === id);
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', 'Service not found');
    if (!input.name.trim() || !this.serviceCategories.some((category) => category.key === input.category)) throw new ApiError(400, 'VALIDATION_FAILED', 'Service name and category are required');
    if ((input.priceBasis === 'custom' && input.priceCents !== null) || (input.priceBasis !== 'custom' && (input.priceCents === null || input.priceCents < 0))) throw new ApiError(400, 'VALIDATION_FAILED', 'Price does not match the selected price basis');
    const previous = this.services[index];
    const changedAt = new Date().toISOString();
    if (previous.priceBasis !== input.priceBasis || previous.priceCents !== input.priceCents) {
      const history = this.servicePriceHistory.get(id) || [];
      history.unshift({ id: `mock-price-history-${Date.now()}`, priceBasis: input.priceBasis, priceCents: input.priceCents, changedAt, note: 'manual catalogue edit' });
      this.servicePriceHistory.set(id, history);
    }
    const updated = { ...previous, ...input, updatedAt: changedAt };
    this.services[index] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async listServicePriceHistory(id: string): Promise<ServicePriceHistory[]> {
    return JSON.parse(JSON.stringify(this.servicePriceHistory.get(id) || []));
  }

  async setServiceActive(id: string, active: boolean): Promise<CatalogueService> {
    const service = this.services.find((entry) => entry.id === id);
    if (!service) throw new ApiError(404, 'NOT_FOUND', 'Service not found');
    service.active = active;
    service.updatedAt = new Date().toISOString();
    return JSON.parse(JSON.stringify(service));
  }

  async addServices(documentId: string, services: ServiceSelection[], idempotencyKey = ''): Promise<Doc> {
    const key = idempotencyKey.trim();
    if (idempotencyKey && (key !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(key))) throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid service addition idempotency key');
    const normalized = services.map((item) => ({ serviceId: item.serviceId.trim(), qty: item.qty || 1 }));
    const fingerprint = JSON.stringify({ documentId, services: normalized });
    const index = this.documents.findIndex((document) => document.id === documentId);
    if (key) {
      const previous = this.documentServiceAdditionIdempotency.get(key);
      if (previous) {
        if (previous.fingerprint !== fingerprint || previous.documentId !== documentId) throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different service addition');
        if (index < 0) throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'The document updated by this key no longer exists');
        return JSON.parse(JSON.stringify(this.documents[index]));
      }
    }
    if (index < 0) throw new ApiError(404, 'NOT_FOUND', 'Document ' + documentId + ' not found');
    const updated = applyServices(this.documents[index], this.services, normalized, this.settings.taxRate);
    this.documents[index] = updated;
    if (key) this.documentServiceAdditionIdempotency.set(key, { fingerprint, documentId });
    return JSON.parse(JSON.stringify(updated));
  }

  async listArchivedClients(): Promise<Client[]> {
    return this.clients
      .filter((client) => this.archivedClientIds.has(client.id))
      .sort((a, b) => a.name.localeCompare(b.name));
  }

  async findPotentialDuplicateClients(input: CreateClientInput): Promise<ClientDuplicateMatch[]> {
    if (!input.name?.trim()) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Client name is required', { name: 'Name is required' });
    }

    const normalizeName = (value: string): string => value.trim().toLowerCase().split(/\s+/).join(' ');
    const normalizePhone = (value: string): string => value.replace(/\D/g, '');
    const inputNames = [input.name, input.contact ?? ''].map(normalizeName).filter(Boolean);
    const phone = normalizePhone(input.phone ?? '');
    const email = input.email?.trim().toLowerCase() ?? '';

    return this.clients.flatMap((client) => {
      const existingNames = [client.name, client.contact].map(normalizeName);
      const reasons: string[] = [];
      if (inputNames.some((name) => existingNames.includes(name))) {
        reasons.push('name/contact');
      }
      if (phone && phone === normalizePhone(client.phone)) {
        reasons.push('phone');
      }
      if (email && email === client.email.trim().toLowerCase()) {
        reasons.push('email');
      }
      return reasons.length > 0
        ? [{ client: { ...client }, archived: this.archivedClientIds.has(client.id), reasons }]
        : [];
    });
  }

  async createClient(input: CreateClientInput): Promise<Client> {
    const rawIdempotencyKey = input.idempotencyKey || '';
    const idempotencyKey = rawIdempotencyKey.trim();
    if (rawIdempotencyKey && (rawIdempotencyKey !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(idempotencyKey))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid client creation idempotency key');
    }
    const { idempotencyKey: _ignoredKey, ...clientRequest } = input;
    const fingerprint = JSON.stringify(clientRequest);
    if (idempotencyKey) {
      const previous = this.clientCreationIdempotency.get(idempotencyKey);
      if (previous) {
        if (previous.fingerprint !== fingerprint) {
          throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different client request');
        }
        const existing = this.clients.find((client) => client.id === previous.clientId);
        if (!existing) {
          throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'The client created by this Idempotency-Key no longer exists; use a new key for a new client');
        }
        return { ...existing };
      }
    }
    if (!input.name || !input.name.trim()) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Client name is required', { name: 'Name is required' });
    }
    const newClient: Client = {
      id: `cli-${Date.now()}-${Math.floor(Math.random() * 1000)}`,
      name: input.name.trim(),
      contact: input.contact?.trim() || '',
      phone: input.phone?.trim() || '',
      email: input.email?.trim() || '',
      address: input.address?.trim() || '',
      notes: input.notes?.trim() || '',
    };
    this.clients.push(newClient);
    if (idempotencyKey) {
      this.clientCreationIdempotency.set(idempotencyKey, { fingerprint, clientId: newClient.id });
    }
    return { ...newClient };
  }

  async updateClient(id: string, input: Partial<CreateClientInput>): Promise<Client> {
    const idx = this.clients.findIndex((c) => c.id === id);
    if (idx === -1) {
      throw new ApiError(404, 'NOT_FOUND', `Client ${id} not found`);
    }
    if (input.name !== undefined && !input.name.trim()) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Client name cannot be empty', { name: 'Name is required' });
    }
    const { idempotencyKey: _ignoredKey, ...changes } = input;
    this.clients[idx] = {
      ...this.clients[idx],
      ...changes,
      name: input.name !== undefined ? input.name.trim() : this.clients[idx].name,
    };
    return { ...this.clients[idx] };
  }

  async archiveClient(id: string): Promise<Client> {
    const client = this.clients.find((item) => item.id === id);
    if (!client) {
      throw new ApiError(404, 'NOT_FOUND', `Client ${id} not found`);
    }
    this.archivedClientIds.add(id);
    return { ...client };
  }

  async restoreClient(id: string): Promise<Client> {
    const client = this.clients.find((item) => item.id === id);
    if (!client) {
      throw new ApiError(404, 'NOT_FOUND', `Client ${id} not found`);
    }
    this.archivedClientIds.delete(id);
    return { ...client };
  }

  // --- Documents ---
  async listDocuments(filters?: DocumentFilters): Promise<Doc[]> {
    let result = this.documents.filter((doc) => !doc.archivedAt);

    if (filters?.type) {
      result = result.filter((d) => d.type === filters.type);
    }
    if (filters?.status) {
      result = result.filter((d) => {
        const derived = d.type === 'invoice'
          ? deriveInvoiceStatus(d, this.today)
          : d.type === 'quotation'
          ? deriveQuotationStatus(d, this.today)
          : d.status;
        return derived === filters.status;
      });
    }
    if (filters?.clientId) {
      result = result.filter((d) => d.clientId === filters.clientId);
    }
    if (filters?.q) {
      const q = filters.q.toLowerCase();
      result = result.filter(
        (d) =>
          (d.number && d.number.toLowerCase().includes(q)) ||
          d.reference.toLowerCase().includes(q) ||
          d.scope.toLowerCase().includes(q)
      );
    }
    if (filters?.from) {
      result = result.filter((d) => (d.issueDate ? d.issueDate >= filters.from! : true));
    }
    if (filters?.to) {
      result = result.filter((d) => (d.issueDate ? d.issueDate <= filters.to! : true));
    }

    return result.sort((a, b) => {
      const dateA = a.issueDate || a.createdAt;
      const dateB = b.issueDate || b.createdAt;
      return dateB.localeCompare(dateA);
    });
  }

  async listArchivedDocuments(): Promise<Doc[]> {
    return JSON.parse(JSON.stringify(this.documents.filter((doc) => !!doc.archivedAt)));
  }

  async getDocument(id: string): Promise<Doc> {
    const doc = this.documents.find((d) => d.id === id);
    if (!doc) {
      throw new ApiError(404, 'NOT_FOUND', `Document ${id} not found`);
    }
    return JSON.parse(JSON.stringify(doc));
  }

  async createDraft(input: CreateDraftInput): Promise<Doc> {
    const rawIdempotencyKey = input.idempotencyKey || '';
    const idempotencyKey = rawIdempotencyKey.trim();
    if (rawIdempotencyKey && (rawIdempotencyKey !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(idempotencyKey))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid document creation idempotency key');
    }
    const { idempotencyKey: _ignoredKey, ...draftRequest } = input;
    const fingerprint = JSON.stringify(draftRequest);
    if (idempotencyKey) {
      const previous = this.documentCreationIdempotency.get(idempotencyKey);
      if (previous) {
        if (previous.fingerprint !== fingerprint) {
          throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different document request');
        }
        const existing = this.documents.find((doc) => doc.id === previous.documentId);
        if (!existing) {
          throw new ApiError(409, 'IDEMPOTENCY_TARGET_DELETED', 'The document created by this Idempotency-Key no longer exists; use a new key for a new document');
        }
        return JSON.parse(JSON.stringify(existing));
      }
    }
    if (!input.type || !input.clientId || !input.reference) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'type, clientId, and reference are required');
    }
    if(!Number.isInteger(input.documentDiscountBasisPoints||0)||(input.documentDiscountBasisPoints||0)<0||(input.documentDiscountBasisPoints||0)>10000||input.lines?.some(line=>!Number.isInteger(line.discountBasisPoints||0)||(line.discountBasisPoints||0)<0||(line.discountBasisPoints||0)>10000))throw new ApiError(400,'VALIDATION_FAILED','Discounts must be between 0 and 100 percent.');
    const client = this.clients.find((item) => item.id === input.clientId);
    if (!client || this.archivedClientIds.has(input.clientId)) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Client not found');
    }

    const lines = (input.lines || []).map((l) => ({...l,discountBasisPoints:l.discountBasisPoints||0,discountCents:calculateLineDiscountCents(l.qty,l.unitPriceCents,l.discountBasisPoints||0),totalCents:calculateLineNetTotal(l.qty,l.unitPriceCents,l.discountBasisPoints||0)}));
    const documentDiscountBasisPoints=input.documentDiscountBasisPoints||0;
    const totals = calculateTotals(lines, this.settings.taxRate, [],documentDiscountBasisPoints);
    const nowIso = new Date().toISOString();

    const folderPath = client ? `C:\\JobCard\\Clients\\${client.name}` : null;

    const newDoc: Doc = {
      id: `doc-${Date.now()}-${++this.nextMockId}`,
      type: input.type,
      number: null,
      clientId: input.clientId,
      jobCardId: input.jobCardId ?? null,
      quotationId: input.quotationId ?? null,
      issueDate: null,
      dueDate: null,
      validUntil: null,
      followUpDate: null,
      archivedAt: null,
      revisionOfQuotationId: null,
      reference: input.reference.trim(),
      scope: input.scope?.trim() || '',
      workItems: input.workItems || [],
      intakeItems: input.intakeItems || [],
      diagnosticSections: input.diagnosticSections || [],
      authorization: input.authorization || {
        technicianSignature: '',
        technicianDate: '',
        clientSignature: '',
        clientDate: '',
      },
      lines,
      taxCents: totals.taxCents,
      subtotalCents: totals.subtotalCents,
      totalCents: totals.totalCents,
      documentDiscountBasisPoints,documentDiscountCents:totals.documentDiscountCents,discountCents:totals.discountCents,
      depositCents: input.depositCents ?? null,
      payments: [],
      status: 'draft',
      terms: input.terms || '',
      exclusions: input.exclusions || '',
      turnaround: input.turnaround || '',
      notes: input.notes || '',
      folderPath,
      createdAt: nowIso,
      updatedAt: nowIso,
    };

    this.documents.push(newDoc);
    if (idempotencyKey) {
      this.documentCreationIdempotency.set(idempotencyKey, { fingerprint, documentId: newDoc.id });
    }
    return JSON.parse(JSON.stringify(newDoc));
  }

  async updateDraft(id: string, input: Partial<CreateDraftInput>): Promise<Doc> {
    const idx = this.documents.findIndex((d) => d.id === id);
    if (idx === -1) {
      throw new ApiError(404, 'NOT_FOUND', `Document ${id} not found`);
    }
    const current = this.documents[idx];
    if (current.number !== null) {
      throw new ApiError(409, 'CANNOT_EDIT_ISSUED', 'Cannot edit an already issued document');
    }
    if(input.documentDiscountBasisPoints!==undefined&&(!Number.isInteger(input.documentDiscountBasisPoints)||input.documentDiscountBasisPoints<0||input.documentDiscountBasisPoints>10000)||input.lines?.some(line=>!Number.isInteger(line.discountBasisPoints||0)||(line.discountBasisPoints||0)<0||(line.discountBasisPoints||0)>10000))throw new ApiError(400,'VALIDATION_FAILED','Discounts must be between 0 and 100 percent.');
    if (
      input.clientId !== undefined &&
      input.clientId !== current.clientId &&
      (!this.clients.some((client) => client.id === input.clientId) ||
        this.archivedClientIds.has(input.clientId))
    ) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Client not found');
    }

    const lines = input.lines !== undefined ? input.lines.map((l) => ({...l,discountBasisPoints:l.discountBasisPoints||0,discountCents:calculateLineDiscountCents(l.qty,l.unitPriceCents,l.discountBasisPoints||0),totalCents:calculateLineNetTotal(l.qty,l.unitPriceCents,l.discountBasisPoints||0)})) : current.lines;
    const documentDiscountBasisPoints=input.documentDiscountBasisPoints!==undefined?input.documentDiscountBasisPoints:(current.documentDiscountBasisPoints||0);
    const totals = calculateTotals(lines, this.settings.taxRate, current.payments,documentDiscountBasisPoints);
    const nowIso = new Date().toISOString();

    const updated: Doc = {
      ...current,
      clientId: input.clientId !== undefined ? input.clientId : current.clientId,
      reference: input.reference !== undefined ? input.reference.trim() : current.reference,
      scope: input.scope !== undefined ? input.scope.trim() : current.scope,
      jobCardId: input.jobCardId !== undefined ? input.jobCardId : current.jobCardId,
      quotationId: input.quotationId !== undefined ? input.quotationId : current.quotationId,
      workItems: input.workItems !== undefined ? input.workItems : current.workItems,
      intakeItems: input.intakeItems !== undefined ? input.intakeItems : current.intakeItems,
      diagnosticSections:
        input.diagnosticSections !== undefined ? input.diagnosticSections : current.diagnosticSections,
      authorization: input.authorization !== undefined ? input.authorization : current.authorization,
      lines,
      depositCents: input.depositCents !== undefined ? input.depositCents : current.depositCents,
      terms: input.terms !== undefined ? input.terms : current.terms,
      exclusions: input.exclusions !== undefined ? input.exclusions : current.exclusions,
      turnaround: input.turnaround !== undefined ? input.turnaround : current.turnaround,
      notes: input.notes !== undefined ? input.notes : current.notes,
      subtotalCents: totals.subtotalCents,
      taxCents: totals.taxCents,
      totalCents: totals.totalCents,
      documentDiscountBasisPoints,documentDiscountCents:totals.documentDiscountCents,discountCents:totals.discountCents,
      updatedAt: nowIso,
    };

    this.documents[idx] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async archiveDraft(id: string): Promise<Doc> {
    const idx = this.documents.findIndex((doc) => doc.id === id);
    if (idx === -1) throw new ApiError(404, 'NOT_FOUND', `Document ${id} not found`);
    const doc = this.documents[idx];
    if (doc.number !== null || doc.status !== 'draft') {
      throw new ApiError(409, 'INVALID_STATE', 'Only an unissued draft can be archived');
    }
    const updated = { ...doc, archivedAt: new Date().toISOString(), updatedAt: new Date().toISOString() };
    this.documents[idx] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async restoreDraft(id: string): Promise<Doc> {
    const idx = this.documents.findIndex((doc) => doc.id === id);
    if (idx === -1) throw new ApiError(404, 'NOT_FOUND', `Document ${id} not found`);
    const doc = this.documents[idx];
    if (doc.number !== null || doc.status !== 'draft') {
      throw new ApiError(409, 'INVALID_STATE', 'Only an unissued draft can be restored');
    }
    const updated = { ...doc, archivedAt: null, updatedAt: new Date().toISOString() };
    this.documents[idx] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async deleteDraft(id: string, confirm: boolean): Promise<Doc> {
    if (!confirm) throw new ApiError(400, 'CONFIRMATION_REQUIRED', 'Deleting a draft requires explicit confirmation');
    const idx = this.documents.findIndex((doc) => doc.id === id);
    if (idx === -1) throw new ApiError(404, 'NOT_FOUND', `Document ${id} not found`);
    const doc = this.documents[idx];
    if (doc.number !== null || doc.status !== 'draft') {
      throw new ApiError(409, 'INVALID_STATE', 'Only an unissued draft can be permanently deleted');
    }
    if (this.documents.some((other) =>
      other.id !== id && (
        other.quotationId === id ||
        other.jobCardId === id ||
        other.revisionOfQuotationId === id
      )
    )) {
      throw new ApiError(409, 'DOCUMENT_IN_USE', 'A linked document prevents this draft from being deleted');
    }
    this.documents.splice(idx, 1);
    return JSON.parse(JSON.stringify(doc));
  }

  async createReplacementQuotation(id: string): Promise<Doc> {
    const source = this.documents.find((doc) => doc.id === id);
    if (!source) throw new ApiError(404, 'NOT_FOUND', `Quotation ${id} not found`);
    if (source.type !== 'quotation' || !source.number || source.status !== 'sent' || source.archivedAt) {
      throw new ApiError(409, 'INVALID_STATE', 'Only an open, issued quotation can be replaced');
    }
    const nowIso = new Date().toISOString();
    const replacement: Doc = {
      ...JSON.parse(JSON.stringify(source)),
      id: `doc-revision-${Date.now()}-${Math.floor(Math.random() * 1000)}`,
      number: null,
      issueDate: null,
      dueDate: null,
      validUntil: null,
      followUpDate: null,
      archivedAt: null,
      revisionOfQuotationId: source.id,
      payments: [],
      status: 'draft',
      createdAt: nowIso,
      updatedAt: nowIso,
    };
    this.documents.push(replacement);
    return JSON.parse(JSON.stringify(replacement));
  }

  async updateIssuedQuotation(
    id: string,
    input: Partial<CreateDraftInput>,
    confirm: boolean
  ): Promise<Doc> {
    if (!confirm) throw new ApiError(400, 'CONFIRMATION_REQUIRED', 'Revising an issued quotation requires confirmation');
    const idx = this.documents.findIndex((doc) => doc.id === id);
    if (idx === -1) throw new ApiError(404, 'NOT_FOUND', `Quotation ${id} not found`);
    const rawIdempotencyKey = input.idempotencyKey || '';
    const idempotencyKey = rawIdempotencyKey.trim();
    if (rawIdempotencyKey && (rawIdempotencyKey !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(idempotencyKey))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid quotation revision idempotency key');
    }
    const { idempotencyKey: _ignoredKey, ...revisionInput } = input;
    const fingerprint = JSON.stringify(revisionInput);
    if (idempotencyKey) {
      const previous = this.quotationRevisionIdempotency.get(idempotencyKey);
      if (previous) {
        if (previous.documentId !== id || previous.fingerprint !== fingerprint) {
          throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different quotation revision request');
        }
        return JSON.parse(JSON.stringify(previous.result));
      }
    }
    const current = this.documents[idx];
    if (current.type !== 'quotation' || !current.number || current.status !== 'sent' || current.archivedAt) {
      throw new ApiError(409, 'INVALID_STATE', 'Only an open, issued quotation can be revised in place');
    }
    if (
      input.clientId === undefined &&
      input.reference === undefined &&
      input.scope === undefined &&
      input.jobCardId === undefined &&
      input.quotationId === undefined &&
      input.workItems === undefined &&
      input.lines === undefined &&
      input.intakeItems === undefined &&
      input.diagnosticSections === undefined &&
      input.authorization === undefined &&
      input.depositCents === undefined &&
      input.documentDiscountBasisPoints === undefined &&
      input.terms === undefined &&
      input.exclusions === undefined &&
      input.turnaround === undefined &&
      input.notes === undefined
    ) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'At least one quotation field must be provided');
    }
    if(input.documentDiscountBasisPoints!==undefined&&(!Number.isInteger(input.documentDiscountBasisPoints)||input.documentDiscountBasisPoints<0||input.documentDiscountBasisPoints>10000))throw new ApiError(400,'VALIDATION_FAILED','Document discount must be between 0 and 100 percent.');
    if (input.lines?.some((line) =>
      !line.description.trim() || line.qty <= 0 || line.unitPriceCents < 0 || !Number.isInteger(line.discountBasisPoints||0) || (line.discountBasisPoints||0)<0 || (line.discountBasisPoints||0)>10000
    )) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid line items');
    }
    const nowIso = new Date().toISOString();
    const lines = input.lines !== undefined ? input.lines.map((line) => ({...line,discountBasisPoints:line.discountBasisPoints||0,discountCents:calculateLineDiscountCents(line.qty,line.unitPriceCents,line.discountBasisPoints||0),totalCents:calculateLineNetTotal(line.qty,line.unitPriceCents,line.discountBasisPoints||0)})) : current.lines;
    const documentDiscountBasisPoints=input.documentDiscountBasisPoints!==undefined?input.documentDiscountBasisPoints:(current.documentDiscountBasisPoints||0);
    const totals = calculateTotals(lines, this.settings.taxRate, current.payments,documentDiscountBasisPoints);
    const updated: Doc = {
      ...current,
      clientId: input.clientId ?? current.clientId,
      reference: input.reference?.trim() ?? current.reference,
      scope: input.scope?.trim() ?? current.scope,
      jobCardId: input.jobCardId !== undefined ? input.jobCardId : current.jobCardId,
      quotationId: input.quotationId !== undefined ? input.quotationId : current.quotationId,
      workItems: input.workItems ?? current.workItems,
      intakeItems: input.intakeItems ?? current.intakeItems,
      diagnosticSections: input.diagnosticSections ?? current.diagnosticSections,
      authorization: input.authorization ?? current.authorization,
      lines,
      depositCents: input.depositCents !== undefined ? input.depositCents : current.depositCents,
      documentDiscountBasisPoints,documentDiscountCents:totals.documentDiscountCents,discountCents:totals.discountCents,
      terms: input.terms ?? current.terms,
      exclusions: input.exclusions ?? current.exclusions,
      turnaround: input.turnaround ?? current.turnaround,
      notes: input.notes ?? current.notes,
      subtotalCents: totals.subtotalCents,
      taxCents: totals.taxCents,
      totalCents: totals.totalCents,
      updatedAt: nowIso,
    };
    this.quotationRevisions.push({
      id: `rev-${Date.now()}-${Math.floor(Math.random() * 1000)}`,
      documentId: current.id,
      recordedAt: nowIso,
      snapshot: JSON.parse(JSON.stringify(current)),
    });
    this.documents[idx] = updated;
    if (idempotencyKey) {
      this.quotationRevisionIdempotency.set(idempotencyKey, {
        fingerprint,
        documentId: id,
        result: JSON.parse(JSON.stringify(updated)),
      });
    }
    return JSON.parse(JSON.stringify(updated));
  }

  async listQuotationRevisions(id: string): Promise<DocumentRevision[]> {
    const doc = this.documents.find((item) => item.id === id);
    if (!doc) throw new ApiError(404, 'NOT_FOUND', `Quotation ${id} not found`);
    if (doc.type !== 'quotation') throw new ApiError(409, 'INVALID_STATE', 'Revision history is available only for quotations');
    return JSON.parse(JSON.stringify(this.quotationRevisions.filter((revision) => revision.documentId === id)));
  }

  async issueDocument(id: string, issueDate?: ISODate): Promise<Doc> {
    const idx = this.documents.findIndex((d) => d.id === id);
    if (idx === -1) {
      throw new ApiError(404, 'NOT_FOUND', `Document ${id} not found`);
    }
    const doc = this.documents[idx];
    if (doc.number !== null) {
      if (doc.status === 'cancelled' || doc.status === 'converted' || doc.status === 'declined') {
        throw new ApiError(409, 'ALREADY_ISSUED', `Document ${id} was already issued and is now ${doc.status}`);
      }
      if (issueDate) {
        const parsedIssueDate = parseISODate(issueDate);
        if (!/^\d{4}-\d{2}-\d{2}$/.test(issueDate) || Number.isNaN(parsedIssueDate.getTime()) || parsedIssueDate.toISOString().slice(0, 10) !== issueDate) {
          throw new ApiError(400, 'VALIDATION_FAILED', 'issueDate must be YYYY-MM-DD');
        }
        if (doc.issueDate !== issueDate) {
          throw new ApiError(409, 'ALREADY_ISSUED', `Document ${id} has already been issued with number ${doc.number}`);
        }
      }
      return JSON.parse(JSON.stringify(doc));
    }
    const replacementSourceIdx = doc.revisionOfQuotationId
      ? this.documents.findIndex((item) => item.id === doc.revisionOfQuotationId)
      : -1;
    if (doc.revisionOfQuotationId && (
      replacementSourceIdx === -1 ||
      this.documents[replacementSourceIdx].type !== 'quotation' ||
      !this.documents[replacementSourceIdx].number ||
      this.documents[replacementSourceIdx].status !== 'sent' ||
      this.documents[replacementSourceIdx].archivedAt
    )) {
      throw new ApiError(409, 'INVALID_STATE', 'The source quotation is no longer open; the replacement cannot be issued');
    }

    const dateToUse = issueDate || this.today;
    const year = parseISODate(dateToUse).getUTCFullYear();
    const assignedNumber = this.getNextNumber(doc.type, year);

    let dueDate = doc.dueDate;
    let validUntil = doc.validUntil;

    if (doc.type === 'invoice') {
      dueDate = addDays(dateToUse, this.settings.defaultTermsDays || 7);
    } else if (doc.type === 'quotation') {
      validUntil = addDays(dateToUse, this.settings.quoteValidityDays || 14);
    }

    const status = doc.type === 'jobcard' ? 'open' : 'sent';
    const nowIso = new Date().toISOString();

    const issuedDoc: Doc = {
      ...doc,
      number: assignedNumber,
      issueDate: dateToUse,
      dueDate,
      validUntil,
      authorization: {
        ...doc.authorization,
        technicianSignature: doc.authorization.technicianSignature.trim() || this.settings.person,
        technicianDate: doc.authorization.technicianDate.trim() || dateToUse,
      },
      status,
      updatedAt: nowIso,
    };

    this.documents[idx] = issuedDoc;
    if (replacementSourceIdx >= 0) {
      this.documents[replacementSourceIdx] = {
        ...this.documents[replacementSourceIdx],
        status: 'cancelled',
        updatedAt: nowIso,
      };
    }
    return JSON.parse(JSON.stringify(issuedDoc));
  }

  async addPayment(id: string, input: AddPaymentInput): Promise<Doc> {
    const idx = this.documents.findIndex((d) => d.id === id);
    if (idx === -1) {
      throw new ApiError(404, 'NOT_FOUND', `Document ${id} not found`);
    }
    const doc = this.documents[idx];
    const rawIdempotencyKey = input.idempotencyKey || '';
    const idempotencyKey = rawIdempotencyKey.trim();
    const method = input.method?.trim() || 'EFT';
    if (!['Cash', 'EFT', 'Card', 'SnapScan', 'Zapper', 'Other'].includes(method)) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Unsupported payment method');
    }
    const reference = input.reference || '';
    const fingerprint = JSON.stringify({ date: input.date, amountCents: input.amountCents, method, reference });
    if (rawIdempotencyKey && (rawIdempotencyKey !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(idempotencyKey))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid payment idempotency key');
    }
    if (idempotencyKey) {
      const previous = this.paymentIdempotency.get(idempotencyKey);
      if (previous) {
        if (previous.documentId !== id || previous.fingerprint !== fingerprint) {
          throw new ApiError(409, 'IDEMPOTENCY_KEY_REUSED', 'This Idempotency-Key was already used for a different payment request');
        }
        return JSON.parse(JSON.stringify(doc));
      }
    }
    if (doc.type !== 'invoice') {
      throw new ApiError(400, 'INVALID_DOCUMENT_TYPE', 'Payments can only be added to invoices');
    }

    if (!input.date || !input.amountCents || input.amountCents <= 0) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Valid payment date and positive amount in cents are required');
    }

    const currentPaid = (doc.payments || []).reduce((acc, p) => acc + p.amountCents - (p.reversedCents||0), 0);
    const balance = doc.totalCents - currentPaid;

    if (input.amountCents > balance) {
      throw new ApiError(
        422,
        'OVERPAYMENT_REJECTED',
        `Payment of ${input.amountCents} cents exceeds outstanding balance of ${balance} cents`
      );
    }

    const payment = {
      id: `pay-${Date.now()}-${Math.floor(Math.random() * 1000)}`,
      date: input.date,
      amountCents: input.amountCents,
      reversedCents:0,
      method,
      reference,
      proofs: [],
      reversals:[],
    };

    const updatedPayments = [...(doc.payments || []), payment];
    const newPaid = currentPaid + input.amountCents;
    const newBalance = doc.totalCents - newPaid;

    let newStatus = doc.status;
    if (newBalance <= 0) {
      newStatus = 'paid';
    } else if (newPaid > 0) {
      newStatus = 'partially_paid';
    }

    const updatedDoc: Doc = {
      ...doc,
      payments: updatedPayments,
      status: newStatus,
      updatedAt: new Date().toISOString(),
    };

    this.documents[idx] = updatedDoc;
    if (idempotencyKey) {
      this.paymentIdempotency.set(idempotencyKey, { documentId: id, fingerprint });
    }
    return JSON.parse(JSON.stringify(updatedDoc));
  }

  async reversePayment(id:string,paymentId:string,input:PaymentReversalInput,idempotencyKey:string):Promise<Doc>{
    const index=this.documents.findIndex((doc)=>doc.id===id);
    if(index<0)throw new ApiError(404,'NOT_FOUND','Document not found');
    const doc=this.documents[index];
    if(doc.type!=='invoice'||!doc.number||doc.status==='cancelled')throw new ApiError(409,'INVALID_STATE','Refunds can only be recorded against issued, non-cancelled invoices');
    const payment=(doc.payments||[]).find((entry)=>entry.id===paymentId);
    if(!payment)throw new ApiError(404,'NOT_FOUND','Invoice payment not found');
    const key=idempotencyKey.trim();
    if(!key||key!==idempotencyKey||!/^[A-Za-z0-9._:-]{8,128}$/.test(key))throw new ApiError(400,'VALIDATION_FAILED','A valid payment reversal idempotency key is required');
    const date=input.date?.trim()||'',reason=input.reason?.trim()||'';
    if(!parseISODate(date)||date>this.today||date<payment.date||!Number.isSafeInteger(input.amountCents)||input.amountCents<=0||!reason||reason.length>1000)throw new ApiError(400,'VALIDATION_FAILED','Refund date, positive amount and reason are invalid');
    const fingerprint=JSON.stringify({documentId:id,paymentId,date,amountCents:input.amountCents,reason});
    const previous=this.paymentReversalIdempotency.get(key);
    if(previous){if(previous.documentId!==id||previous.paymentId!==paymentId||previous.fingerprint!==fingerprint)throw new ApiError(409,'IDEMPOTENCY_KEY_REUSED','This key was used for a different payment reversal');return JSON.parse(JSON.stringify(doc));}
    const reversed=payment.reversedCents||0;
    const remaining=payment.amountCents-reversed;
    if(input.amountCents>remaining)throw new ApiError(422,'REVERSAL_EXCEEDS_PAYMENT',`Refund of ${input.amountCents} cents exceeds unreversed payment balance of ${remaining} cents`);
    const now=new Date().toISOString();
    const reversal:PaymentReversal={id:'mock-payment-reversal-'+this.nextMockId++,date,amountCents:input.amountCents,reason,createdAt:now};
    payment.reversedCents=reversed+input.amountCents;
    payment.reversals=[...(payment.reversals||[]),reversal];
    const netPaid=(doc.payments||[]).reduce((sum,entry)=>sum+entry.amountCents-(entry.reversedCents||0),0);
    doc.status=netPaid<=0?'sent':netPaid>=doc.totalCents?'paid':'partially_paid';
    doc.updatedAt=now;
    this.paymentReversalIdempotency.set(key,{documentId:id,paymentId,fingerprint});
    return JSON.parse(JSON.stringify(doc));
  }

  async listPaymentProofs(paymentId: string): Promise<PaymentProof[]> {
    const payment = this.documents.flatMap((doc) => doc.payments || []).find((entry) => entry.id === paymentId);
    if (!payment) throw new ApiError(404, 'NOT_FOUND', 'Payment not found');
    return JSON.parse(JSON.stringify(payment.proofs || []));
  }

  async uploadPaymentProof(paymentId: string, file: File): Promise<PaymentProof> {
    const payment = this.documents.flatMap((doc) => doc.payments || []).find((entry) => entry.id === paymentId);
    if (!payment) throw new ApiError(404, 'NOT_FOUND', 'Payment not found');
    if (!file.size) throw new ApiError(400, 'EMPTY_FILE', 'Uploaded file is empty');
    if (file.size > 10 * 1024 * 1024) throw new ApiError(413, 'UPLOAD_TOO_LARGE', 'Upload exceeds the 10 MB file limit');
    const extension = file.name.toLowerCase().slice(file.name.lastIndexOf('.'));
    const mimeTypes: Record<string, string> = { '.pdf': 'application/pdf', '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.webp': 'image/webp' };
    const mimeType = mimeTypes[extension];
    if (!mimeType) throw new ApiError(415, 'UNSUPPORTED_MEDIA_TYPE', 'Only PDF, PNG, JPEG and WebP files are accepted');
    const proof: PaymentProof = { id: 'mock-payment-proof-' + Date.now() + '-' + this.nextMockId++, paymentId, originalFilename: file.name, mimeType, sizeBytes: file.size, sha256: '0'.repeat(64), uploadedAt: new Date().toISOString() };
    payment.proofs = [...(payment.proofs || []), proof];
    this.paymentProofFiles.set(proof.id, new Blob([file], { type: mimeType }));
    return { ...proof };
  }

  async getPaymentProofFile(id: string): Promise<Blob> {
    const file = this.paymentProofFiles.get(id);
    if (!file) throw new ApiError(404, 'NOT_FOUND', 'Payment proof not found');
    return file;
  }

  async updateStatus(id: string, status: string, reason?: string): Promise<Doc> {
    const idx = this.documents.findIndex((d) => d.id === id);
    if (idx === -1) {
      throw new ApiError(404, 'NOT_FOUND', `Document ${id} not found`);
    }
    if (status === 'cancelled' && !reason?.trim()) throw new ApiError(400, 'VALIDATION_FAILED', 'A cancellation reason is required');
    if ((reason?.length ?? 0) > 1000) throw new ApiError(400, 'VALIDATION_FAILED', 'Cancellation reason must be 1,000 characters or fewer');
    const updated: Doc = {
      ...this.documents[idx],
      status,
      updatedAt: new Date().toISOString(),
    };
    this.documents[idx] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async setFollowUp(id: string, followUpDate: ISODate | null): Promise<Doc> {
    const idx = this.documents.findIndex((d) => d.id === id);
    if (idx === -1) {
      throw new ApiError(404, 'NOT_FOUND', `Document ${id} not found`);
    }
    const doc = this.documents[idx];
    if (doc.type !== 'invoice') {
      throw new ApiError(400, 'INVALID_DOCUMENT_TYPE', 'Follow-up dates apply to invoices only');
    }
    if (followUpDate !== null && (!/^\d{4}-\d{2}-\d{2}$/.test(followUpDate) || Number.isNaN(parseISODate(followUpDate).getTime()))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'followUpDate must be YYYY-MM-DD or null');
    }
    if (!doc.number || doc.status === 'cancelled') {
      throw new ApiError(409, 'INVALID_STATE', 'Follow-up dates can only be set on issued, non-cancelled invoices');
    }
    const updated: Doc = { ...doc, followUpDate, updatedAt: new Date().toISOString() };
    this.documents[idx] = updated;
    return JSON.parse(JSON.stringify(updated));
  }

  async convertQuotation(id: string): Promise<Doc> {
    const idx = this.documents.findIndex((d) => d.id === id);
    if (idx === -1) {
      throw new ApiError(404, 'NOT_FOUND', `Quotation ${id} not found`);
    }
    const quo = this.documents[idx];
    if (quo.type !== 'quotation') {
      throw new ApiError(409, 'INVALID_STATE', 'Only quotations can be converted to invoices');
    }
    if (quo.status === 'converted') {
      const existingInvoice = this.documents.find((doc) => doc.type === 'invoice' && doc.quotationId === quo.id);
      if (existingInvoice) {
        return JSON.parse(JSON.stringify(existingInvoice));
      }
      throw new ApiError(409, 'INVALID_STATE', 'Quotation is already converted but its linked invoice could not be found');
    }

    const newInvoiceId = `inv-conv-${Date.now()}-${Math.floor(Math.random() * 1000)}`;
    const { invoice, updatedQuotation } = convertQuotationToInvoice(quo, newInvoiceId);

    this.documents[idx] = updatedQuotation;
    this.documents.push(invoice);
    return JSON.parse(JSON.stringify(invoice));
  }

  async exportDocument(id: string, format: 'docx' | 'pdf'): Promise<Blob> {
    const doc = await this.getDocument(id);
    if (doc.number === null) {
      throw new ApiError(400, 'DRAFT_CANNOT_EXPORT', 'Drafts cannot be exported. Only issued documents can be exported.');
    }
    if (format === 'pdf' && !this.capabilities.pdf) {
      throw new ApiError(501, 'FORMAT_NOT_SUPPORTED', 'PDF export capability is not supported on backend');
    }
    if (format === 'docx' && !this.capabilities.docx) {
      throw new ApiError(501, 'FORMAT_NOT_SUPPORTED', 'DOCX export capability is not supported on backend');
    }

    const mime = format === 'pdf' ? 'application/pdf' : 'application/vnd.openxmlformats-officedocument.wordprocessingml.document';
    const content = `Mock binary content for ${doc.number} (${format.toUpperCase()})`;
    return new Blob([content], { type: mime });
  }

  async revealFolder(id: string): Promise<{ success: boolean; path: string }> {
    const doc = await this.getDocument(id);
    if (!this.capabilities.revealInFolder) {
      throw new ApiError(501, 'NOT_SUPPORTED', 'Reveal folder capability is not supported');
    }
    const path = doc.folderPath || `C:\\JobCard\\Clients\\${doc.clientId}`;
    return { success: true, path };
  }

  // --- Dashboard ---
  async getDashboard(year?: number): Promise<DashboardSummary> {
    const targetYear = year || parseISODate(this.today).getUTCFullYear();
    const invoices = this.documents.filter((d) => d.type === 'invoice' && !d.archivedAt);

    let invoicedCents = 0;
    let paidCents = 0;
    let outstandingCents = 0;
    let overdueCents = 0;

    const statusCounts: Record<string, number> = {
      draft: 0,
      sent: 0,
      partially_paid: 0,
      paid: 0,
      overdue: 0,
      cancelled: 0,
    };

    let followUpsDue = 0;
    let dueNext7Count = 0;
    let dueNext7Cents = 0;

    const ageing = {
      d1_30: 0,
      d31_60: 0,
      d61_90: 0,
      d90plus: 0,
    };

    const monthlyMap: Record<number, { jobs: number; invoicedCents: number; paidCents: number; outstandingCents: number }> = {};
    for (let m = 1; m <= 12; m++) {
      monthlyMap[m] = { jobs: 0, invoicedCents: 0, paidCents: 0, outstandingCents: 0 };
    }

    // Also count job cards per month
    for (const jc of this.documents.filter((d) => d.type === 'jobcard' && !d.archivedAt)) {
      if (jc.issueDate) {
        const d = parseISODate(jc.issueDate);
        if (d.getUTCFullYear() === targetYear) {
          const m = d.getUTCMonth() + 1;
          monthlyMap[m].jobs += 1;
        }
      }
    }

    for (const inv of invoices) {
      const derivedStatus = deriveInvoiceStatus(inv, this.today);
      if (statusCounts[derivedStatus] !== undefined) {
        statusCounts[derivedStatus] += 1;
      }

      if (derivedStatus === 'cancelled') continue;

      const invPaid = paidSum(inv.payments);
      const invBalance = inv.totalCents - invPaid;

      // Filter by issueDate year if issued
      if (inv.issueDate) {
        const d = parseISODate(inv.issueDate);
        if (d.getUTCFullYear() === targetYear) {
          invoicedCents += inv.totalCents;
          paidCents += invPaid;
          outstandingCents += invBalance;

          const m = d.getUTCMonth() + 1;
          monthlyMap[m].invoicedCents += inv.totalCents;
          monthlyMap[m].paidCents += invPaid;
          monthlyMap[m].outstandingCents += invBalance;
        }
      }

      // Overdue & Ageing buckets
      const daysOverdue = calculateDaysOverdue(inv.dueDate, this.today, invBalance);
      if (daysOverdue !== null && daysOverdue > 0) {
        overdueCents += invBalance;
        if (daysOverdue <= 30) {
          ageing.d1_30 += invBalance;
        } else if (daysOverdue <= 60) {
          ageing.d31_60 += invBalance;
        } else if (daysOverdue <= 90) {
          ageing.d61_90 += invBalance;
        } else {
          ageing.d90plus += invBalance;
        }
      }

      // Follow-ups: reminder date reached on an unpaid invoice
      if (inv.followUpDate && invBalance > 0 && inv.followUpDate <= this.today) {
        followUpsDue += 1;
      }

      // Attention: due in next 7 days
      if (inv.dueDate && invBalance > 0) {
        const todayMs = parseISODate(this.today).getTime();
        const dueMs = parseISODate(inv.dueDate).getTime();
        const diffDays = Math.round((dueMs - todayMs) / (1000 * 60 * 60 * 24));
        if (diffDays >= 0 && diffDays <= 7) {
          dueNext7Count += 1;
          dueNext7Cents += invBalance;
        }
      }
    }

    const monthly = Object.keys(monthlyMap).map((mKey) => {
      const m = Number(mKey);
      return {
        month: m,
        ...monthlyMap[m],
      };
    });

    return {
      year: targetYear,
      totals: {
        invoicedCents,
        paidCents,
        outstandingCents,
        overdueCents,
      },
      statusCounts,
      attention: {
        followUpsDue,
        dueNext7Count,
        dueNext7Cents,
      },
      ageing,
      monthly,
      nextNumbers: {
        jobcard: this.getNextNumber('jobcard', targetYear),
        quotation: this.getNextNumber('quotation', targetYear),
        invoice: this.getNextNumber('invoice', targetYear),
      },
    };
  }

  async listActionApprovals(): Promise<ActionApproval[]> { return []; }

  async listApprovalHistory(_limit = 50): Promise<ActionApproval[]> { return []; }

  async decideActionApproval(_id: string, _approve: boolean): Promise<ActionApproval> {
    throw new ApiError(404, 'NOT_FOUND', 'Approval queue is available in the desktop application only.');
  }
  async reconcileActionApproval(_id: string, _outcome: 'confirmed_executed' | 'confirmed_not_executed', _explanation: string): Promise<ActionApproval> {
    throw new ApiError(404, 'NOT_FOUND', 'Approval reconciliation is available in the desktop application only.');
  }

  // --- Settings & Storage ---
  async getSettings(): Promise<Settings> {
    return { ...this.settings };
  }

  async updateSettings(settings: Settings): Promise<Settings> {
    this.settings = { ...settings };
    return { ...this.settings };
  }

  async getStorage(): Promise<Storage> {
    return { ...this.storage };
  }

  async getBackupStatus(): Promise<BackupStatus> {
    return { ...this.backupStatus };
  }

  async runBackup(): Promise<BackupStatus> {
    const now = new Date().toISOString();
    this.backupStatus = {
      enabled: this.settings.backupEnabled,
      running: false,
      lastAttemptAt: now,
      lastSuccessAt: now,
      nextRunAt: this.settings.backupEnabled
        ? new Date(Date.now() + this.settings.backupIntervalDays * 86400000).toISOString()
        : undefined,
      lastBackup: 'mock-backup.zip',
      retainedCount: 1,
    };
    return { ...this.backupStatus };
  }

  async exportFullBackup(): Promise<Blob> {
    return new Blob(["Mock JobCard backup is unavailable in demo mode."],{type:"text/plain"});
  }
  async importData(_file: File, _destination: string): Promise<DataImportResult> {
    throw new ApiError(501,"DEMO_UNAVAILABLE","Data import is available in the desktop application only.");
  }
  async activateImportedProfile(_destination: string): Promise<void> {
    throw new ApiError(501,"DEMO_UNAVAILABLE","Profile activation is available in the desktop application only.");
  }
  async pickStorageFolder(_initial: string, _kind: string): Promise<string> {
    return "";
  }

  async moveDataLocation(_destination: string): Promise<void> {
    throw new ApiError(501,"DEMO_UNAVAILABLE","Data location management is available in the desktop application only.");
  }
  async getCapabilities(): Promise<Capabilities> {
    return { ...this.capabilities };
  }

  async exportRegisterSpreadsheet(): Promise<Blob> {
    const csvOrXlsx = `Document Register\nTotal Documents: ${this.documents.length}\n`;
    return new Blob([csvOrXlsx], {
      type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    });
  }

  // Helper for sequential numbering continuation
  public getNextNumber(type: DocType, year: number): string {
    const prefix = type === 'jobcard' ? 'JC' : type === 'quotation' ? 'QUO' : 'INV';
    const regex = new RegExp(`^${prefix}-${year}-(\\d+)$`);

    let maxNum = 0;
    for (const d of this.documents) {
      if (d.type === type && d.number) {
        const match = d.number.match(regex);
        if (match) {
          const num = parseInt(match[1], 10);
          if (num > maxNum) maxNum = num;
        }
      }
    }

    const nextSeq = String(maxNum + 1).padStart(3, '0');
    return `${prefix}-${year}-${nextSeq}`;
  }
}

function mockStockLines(item: StockItem, quantity: number, courierShare: number): Doc['lines'] {
  const baseCourierPerUnit = Math.floor(courierShare / quantity);
  const extraUnits = courierShare % quantity;
  const basePrice = Math.round((item.unitCostCents + baseCourierPerUnit) * (100 + item.markupPercent) / 100);
  const baseQty = quantity - extraUnits;
  const lines: Doc['lines'] = [];
  if (baseQty > 0) lines.push({ description: item.description, qty: baseQty, unitPriceCents: basePrice, totalCents: Math.round(baseQty * basePrice) });
  if (extraUnits > 0) {
    const extraPrice = Math.round((item.unitCostCents + baseCourierPerUnit + 1) * (100 + item.markupPercent) / 100);
    if (extraPrice === basePrice) return [{ description: item.description, qty: quantity, unitPriceCents: basePrice, totalCents: Math.round(quantity * basePrice) }];
    lines.push({ description: item.description, qty: extraUnits, unitPriceCents: extraPrice, totalCents: Math.round(extraUnits * extraPrice) });
  }
  return lines;
}
