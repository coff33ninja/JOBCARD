import {
  Client,
  Doc,
  DocType,
  ISODate,
  Cents,
  LineItem,
  WorkItem,
  IntakeItem,
  DiagnosticSection,
  Authorization,
  Settings,
  Storage,
  Capabilities,
  DashboardSummary,
  DocumentRevision,
  ClientDuplicateMatch,
  StockAllocationResult,
  StockReservation, StockReservationInput, StockReservationStatus, StockReservationConversionResult,
  StockSerial, StockSerialEventInput,
  StockAllocation,
  StockAllocationReversalResult,
  StockAdjustmentInput,
  StockAdjustmentResult,
  StockAdjustment,
  StockIntakeInput,
  StockItem,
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
  SupplierCreditNoteInput,
  SupplierReturn, SupplierReturnInput, SupplierReturnStatus, SupplierReturnCreditInput,
  SupplierReturnDispatch, SupplierReturnDispatchInput, SupplierReturnDispatchStatus, SupplierReturnDispatchProof, SupplierReturnDispatchProofType,
  PaymentReversalInput,
  SupplierInvoiceDocument,
  SupplierPaymentProof,
  Contract,
  ContractDocument,
  ContractDocumentKind,
  ContractInput,
  ContractStatus,
  PaymentProof,
} from './types.ts';

export interface DocumentFilters {
  type?: DocType;
  status?: string;
  clientId?: string;
  q?: string;
  from?: ISODate;
  to?: ISODate;
}

export interface CreateClientInput {
  /** Reuse this key when retrying the same client creation after an uncertain network result. */
  idempotencyKey?: string;
  name: string;
  contact?: string;
  phone?: string;
  email?: string;
  address?: string;
  notes?: string;
}

export interface CreateDraftInput {
  /** Reuse this key when retrying the same draft creation after an uncertain network result. */
  idempotencyKey?: string;
  type: DocType;
  clientId: string;
  reference: string;
  scope?: string;
  jobCardId?: string | null;
  quotationId?: string | null;
  workItems?: WorkItem[];
  intakeItems?: IntakeItem[];
  diagnosticSections?: DiagnosticSection[];
  authorization?: Authorization;
  lines?: LineItem[];
  depositCents?: Cents | null;
  documentDiscountBasisPoints?: number;
  terms?: string;
  exclusions?: string;
  turnaround?: string;
  notes?: string;
}

export interface AddPaymentInput {
  date: ISODate;
  amountCents: Cents;
  method: string;
  reference?: string;
  /** Reuse this key when retrying the same payment after an uncertain network result. */
  idempotencyKey?: string;
}

export interface ApiClient {
  listActionApprovals(): Promise<ActionApproval[]>;
  listApprovalHistory(limit?: number): Promise<ActionApproval[]>;
  decideActionApproval(id: string, approve: boolean): Promise<ActionApproval>;
  reconcileActionApproval(id: string, outcome: 'confirmed_executed' | 'confirmed_not_executed', explanation: string): Promise<ActionApproval>;
  listContracts(filters?: { status?: ContractStatus; clientId?: string }): Promise<Contract[]>;
  getContract(id: string): Promise<Contract>;
  createContract(input: ContractInput): Promise<Contract>;
  updateContract(id: string, input: ContractInput): Promise<Contract>;
  setContractStatus(id: string, status: ContractStatus): Promise<Contract>;
  listContractDocuments(contractId: string): Promise<ContractDocument[]>;
  uploadContractDocument(contractId: string, file: File, kind: ContractDocumentKind): Promise<ContractDocument>;
  getContractDocumentFile(id: string): Promise<Blob>;
  listClients(): Promise<Client[]>;
  listStockItems(): Promise<StockItem[]>;
  listStockReservations(): Promise<StockReservation[]>;
  listStockSerials(): Promise<StockSerial[]>;
  recordStockSerialEvent(id: string, input: StockSerialEventInput, idempotencyKey: string): Promise<StockSerial>;
  createStockReservation(input: StockReservationInput, idempotencyKey: string): Promise<StockReservation>;
  setStockReservationStatus(id: string, status: StockReservationStatus, note: string): Promise<StockReservation>;
  convertStockReservation(id: string, idempotencyKey: string): Promise<StockReservationConversionResult>;
  adjustStock(itemId: string, input: StockAdjustmentInput): Promise<StockAdjustmentResult>;
  listStockAdjustments(): Promise<StockAdjustment[]>;
  listStockAllocations(): Promise<StockAllocation[]>;
  reverseStockAllocation(allocationId: string, reason: string, idempotencyKey: string): Promise<StockAllocationReversalResult>;
  createStockIntake(input: StockIntakeInput): Promise<StockItem[]>;
  allocateStock(itemId: string, clientId: string, quantity: number, idempotencyKey?: string): Promise<StockAllocationResult>;
  listSuppliers(includeArchived?: boolean): Promise<Supplier[]>;
  createSupplier(input: SupplierInput): Promise<Supplier>;
  updateSupplier(id: string, input: SupplierInput): Promise<Supplier>;
  setSupplierArchived(id: string, archived: boolean): Promise<Supplier>;
  listCouriers(includeArchived?: boolean): Promise<Courier[]>;
  createCourier(input: CourierInput): Promise<Courier>;
  updateCourier(id: string, input: CourierInput): Promise<Courier>;
  setCourierArchived(id: string, archived: boolean): Promise<Courier>;
  createCourierService(courierId: string, input: CourierServiceInput): Promise<CourierService>;
  updateCourierService(id: string, input: CourierServiceInput): Promise<CourierService>;
  setCourierServiceArchived(id: string, archived: boolean): Promise<CourierService>;
  listPurchases(filters?: { supplierId?: string; status?: PurchaseStatus; from?: ISODate; to?: ISODate }): Promise<Purchase[]>;
  createPurchase(input: PurchaseInput, idempotencyKey: string): Promise<Purchase>;
  updatePurchase(id: string, input: PurchaseUpdateInput): Promise<Purchase>;
  setPurchaseStatus(id: string, status: "ordered" | "cancelled"): Promise<Purchase>;
  addPurchaseLine(id: string, input: PurchaseLineInput, idempotencyKey?: string): Promise<Purchase>;
  updatePurchaseLine(id: string, lineId: string, input: PurchaseLineInput): Promise<Purchase>;
  deletePurchaseLine(id: string, lineId: string): Promise<Purchase>;
  listPurchaseReceipts(id: string): Promise<PurchaseReceipt[]>;
  receivePurchase(id: string, input: ReceivePurchaseInput, idempotencyKey: string): Promise<PurchaseReceiptResult>;
  listPurchaseShipments(id: string): Promise<PurchaseShipment[]>;
  createPurchaseShipment(id: string, input: PurchaseShipmentInput, idempotencyKey: string): Promise<PurchaseShipment>;
  setPurchaseShipmentStatus(id: string, status: PurchaseShipmentStatus, note?: string): Promise<PurchaseShipment>;
  createPurchaseShipmentParcel(id: string, input: PurchaseShipmentParcelInput, idempotencyKey: string): Promise<PurchaseShipmentParcel>;
  setPurchaseShipmentParcelStatus(id: string, parcelId: string, status: PurchaseShipmentStatus, note?: string): Promise<PurchaseShipmentParcel>;
  listSupplierInvoices(supplierId: string): Promise<SupplierInvoice[]>;
  listSupplierPaymentBatches(supplierId: string): Promise<SupplierPaymentBatch[]>;
  createSupplierPaymentBatch(supplierId: string, input: SupplierPaymentBatchInput, idempotencyKey: string): Promise<SupplierPaymentBatch>;
  listPurchaseSupplierInvoices(purchaseId: string): Promise<SupplierInvoice[]>;
  createSupplierInvoice(purchaseId: string, input: SupplierInvoiceInput, idempotencyKey: string): Promise<SupplierInvoice>;
  getSupplierInvoiceReconciliation(invoiceId: string): Promise<SupplierInvoiceReconciliation>;
  reconcileSupplierInvoice(invoiceId: string, input: SupplierInvoiceReconciliationInput): Promise<SupplierInvoiceReconciliation>;
  addSupplierPayment(invoiceId: string, input: SupplierPaymentInput, idempotencyKey: string): Promise<SupplierInvoice>;
  createSupplierCreditNote(invoiceId: string, input: SupplierCreditNoteInput, idempotencyKey: string): Promise<SupplierInvoice>;
  listSupplierReturns(): Promise<SupplierReturn[]>;
  createSupplierReturn(input: SupplierReturnInput, idempotencyKey: string): Promise<SupplierReturn>;
  setSupplierReturnStatus(id: string, status: SupplierReturnStatus, note: string): Promise<SupplierReturn>;
  linkSupplierReturnCreditNote(id: string, input: SupplierReturnCreditInput): Promise<SupplierReturn>;
  listSupplierReturnDispatches(): Promise<SupplierReturnDispatch[]>;
  createSupplierReturnDispatch(returnId: string, input: SupplierReturnDispatchInput, idempotencyKey: string): Promise<SupplierReturnDispatch>;
  setSupplierReturnDispatchStatus(id: string, status: SupplierReturnDispatchStatus, note: string): Promise<SupplierReturnDispatch>;
  uploadSupplierReturnDispatchProof(id: string, proofType: SupplierReturnDispatchProofType, file: File): Promise<SupplierReturnDispatchProof>;
  downloadSupplierReturnDispatchProof(id: string): Promise<Blob>;
  reverseSupplierPayment(invoiceId: string, paymentId: string, input: SupplierPaymentReversalInput, idempotencyKey: string): Promise<SupplierInvoice>;
  voidSupplierInvoice(invoiceId: string, reason: string): Promise<SupplierInvoice>;
  listSupplierInvoiceDocuments(invoiceId: string): Promise<SupplierInvoiceDocument[]>;
  uploadSupplierInvoiceDocument(invoiceId: string, file: File): Promise<SupplierInvoiceDocument>;
  downloadSupplierInvoiceDocument(documentId: string): Promise<Blob>;
  listSupplierPaymentProofs(invoiceId: string, paymentId: string): Promise<SupplierPaymentProof[]>;
  uploadSupplierPaymentProof(invoiceId: string, paymentId: string, file: File): Promise<SupplierPaymentProof>;
  downloadSupplierPaymentProof(proofId: string): Promise<Blob>;
  listServices(includeInactive?: boolean): Promise<CatalogueService[]>;
  listServiceCategories(): Promise<ServiceCategory[]>;
  createService(input: CreateCatalogueServiceInput): Promise<CatalogueService>;
  createServiceCategory(input: ServiceCategory): Promise<ServiceCategory>;
  updateServiceCategory(key: string, input: ServiceCategoryUpdateInput): Promise<ServiceCategory>;
  deleteServiceCategory(key: string): Promise<void>;
  listServiceUsage(): Promise<ServiceUsage[]>;
  updateService(id: string, input: UpdateCatalogueServiceInput): Promise<CatalogueService>;
  listServicePriceHistory(id: string): Promise<ServicePriceHistory[]>;
  setServiceActive(id: string, active: boolean): Promise<CatalogueService>;
  addServices(documentId: string, services: ServiceSelection[], idempotencyKey?: string): Promise<Doc>;
  listArchivedClients(): Promise<Client[]>;
  findPotentialDuplicateClients(input: CreateClientInput): Promise<ClientDuplicateMatch[]>;
  createClient(input: CreateClientInput): Promise<Client>;
  updateClient(id: string, input: Partial<CreateClientInput>): Promise<Client>;
  archiveClient(id: string): Promise<Client>;
  restoreClient(id: string): Promise<Client>;

  listDocuments(filters?: DocumentFilters): Promise<Doc[]>;
  listArchivedDocuments(): Promise<Doc[]>;
  getDocument(id: string): Promise<Doc>;
  createDraft(input: CreateDraftInput): Promise<Doc>;
  updateDraft(id: string, input: Partial<CreateDraftInput>): Promise<Doc>;
  archiveDraft(id: string): Promise<Doc>;
  restoreDraft(id: string): Promise<Doc>;
  deleteDraft(id: string, confirm: boolean): Promise<Doc>;
  createReplacementQuotation(id: string): Promise<Doc>;
  updateIssuedQuotation(id: string, input: Partial<CreateDraftInput>, confirm: boolean): Promise<Doc>;
  listQuotationRevisions(id: string): Promise<DocumentRevision[]>;
  issueDocument(id: string, issueDate?: ISODate): Promise<Doc>;
  addPayment(id: string, input: AddPaymentInput): Promise<Doc>;
  reversePayment(id:string,paymentId:string,input:PaymentReversalInput,idempotencyKey:string):Promise<Doc>;
  listPaymentProofs(paymentId: string): Promise<PaymentProof[]>;
  uploadPaymentProof(paymentId: string, file: File): Promise<PaymentProof>;
  getPaymentProofFile(id: string): Promise<Blob>;
  updateStatus(id: string, status: string, reason?: string): Promise<Doc>;
  setFollowUp(id: string, followUpDate: ISODate | null): Promise<Doc>;
  convertQuotation(id: string): Promise<Doc>;
  exportDocument(id: string, format: 'docx' | 'pdf'): Promise<Blob>;
  revealFolder(id: string): Promise<{ success: boolean; path: string }>;

  getDashboard(year?: number): Promise<DashboardSummary>;
  getSettings(): Promise<Settings>;
  updateSettings(settings: Settings): Promise<Settings>;
  getStorage(): Promise<Storage>;
  getBackupStatus(): Promise<BackupStatus>;
  runBackup(): Promise<BackupStatus>;
  exportFullBackup(): Promise<Blob>;
  importData(file: File, destination: string): Promise<DataImportResult>;
  activateImportedProfile(destination: string): Promise<void>;
  moveDataLocation(destination: string, kind?: "data" | "clients" | "templates"): Promise<void>;
  pickStorageFolder(initial: string, kind: string): Promise<string>;
  getCapabilities(): Promise<Capabilities>;
  exportRegisterSpreadsheet(): Promise<Blob>;
}
