export type Cents = number;
export type ISODate = string; // "YYYY-MM-DD"

export interface Client {
  id: string;
  name: string;
  contact: string;
  phone: string;
  email: string;
  address: string;
  notes: string;
}

export interface ClientDuplicateMatch {
  client: Client;
  archived: boolean;
  reasons: string[];
}

export interface LineItem {
  description: string;
  detail?: string;
  qty: number;
  unitPriceCents: Cents;
  totalCents: Cents;
  discountBasisPoints?: number;
  discountCents?: Cents;
  /** Snapshot of the catalogue service this line was created from (all optional). */
  serviceId?: string;
  serviceCode?: string;
  /** "from" = indicative, unconfirmed price (blocks issuing an invoice); set to "fixed" once agreed. */
  priceBasis?: 'fixed' | 'from' | 'per_unit';
  cataloguePriceCents?: Cents;
}

// ---------- Service catalogue ----------

export type PriceBasis = 'fixed' | 'from' | 'custom' | 'per_unit';
export type DeliveryMode = 'remote' | 'onsite' | 'workshop' | 'hybrid';

export interface ServiceCategory {
  key: string;
  label: string;
  sortOrder: number;
}

export interface ServiceUsage {
  serviceId: string;
  count: number;
  lastUsedAt: string;
}

export interface ServicePriceHistory {
  id: string;
  priceBasis: PriceBasis;
  priceCents: Cents | null;
  changedAt: string;
  note: string;
}

export type CreateCatalogueServiceInput = Omit<CatalogueService, 'id' | 'active' | 'createdAt' | 'updatedAt'>;
export type ServiceCategoryUpdateInput = Pick<ServiceCategory, 'label' | 'sortOrder'>;
export type UpdateCatalogueServiceInput = Pick<CatalogueService,
  'name' | 'category' | 'deliveryMode' | 'priceBasis' | 'priceCents' | 'priceUnit' | 'durationText' |
  'description' | 'outcome' | 'exclusions' | 'notes' | 'quoteRequired' | 'bookingAction' | 'sortOrder'>;

export interface CatalogueService {
  id: string;
  code: string;
  name: string;
  category: string;
  deliveryMode: DeliveryMode;
  priceBasis: PriceBasis;
  priceCents: Cents | null; // null for custom services
  priceUnit: string; // service | hour | device_month | visit | pc
  durationText: string;
  description: string;
  outcome: string;
  exclusions: string;
  notes: string;
  quoteRequired: boolean;
  bookingAction: string;
  sortOrder: number;
  active: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface ServiceSelection {
  serviceId: string;
  qty?: number; // defaults to 1
}

export type ContractStatus = 'draft' | 'active' | 'paused' | 'ended' | 'cancelled';
export type ContractBillingCycle = 'weekly' | 'monthly' | 'quarterly' | 'annual' | 'once_off';
export type ContractDocumentKind = 'signed_contract' | 'addendum' | 'acceptance' | 'other';
export interface ContractDocument {
  id: string; contractId: string; kind: ContractDocumentKind; originalFilename: string;
  mimeType: string; sizeBytes: number; sha256: string; uploadedAt: string;
}
export interface Contract {
  id: string; clientId: string; clientName: string; title: string; status: ContractStatus;
  startDate: ISODate; endDate: ISODate | null; billingCycle: ContractBillingCycle;
  billingDay: number | null; amountCents: Cents; description: string; notes: string;
  createdAt: string; updatedAt: string; documents: ContractDocument[];
}
export interface ContractInput {
  idempotencyKey?: string;
  clientId: string; title: string; status?: ContractStatus; startDate: ISODate;
  endDate: ISODate | null; billingCycle: ContractBillingCycle; billingDay: number | null;
  amountCents: Cents; description: string; notes: string;
}

export interface PaymentProof {
  id: string; paymentId: string; originalFilename: string; mimeType: string;
  sizeBytes: number; sha256: string; uploadedAt: string;
}

export interface PaymentReversal { id:string; date:ISODate; amountCents:Cents; reason:string; createdAt:string; }
export interface PaymentReversalInput { date:ISODate; amountCents:Cents; reason:string; }
export interface Payment {
  id: string;
  date: ISODate;
  amountCents: Cents;
  reversedCents?: Cents;
  method: string;
  reference: string;
  proofs?: PaymentProof[];
  reversals?: PaymentReversal[];
}

export type DocType = "quotation" | "invoice" | "jobcard";

export interface WorkItem {
  title: string;
  detail: string;
}

export interface IntakeItem {
  label: string;
  value: string;
}

export interface DiagnosticSection {
  title: string;
  status: string;
  details: string;
}

export interface Authorization {
  technicianSignature: string;
  technicianDate: string;
  clientSignature: string;
  clientDate: string;
}

export interface Doc {
  id: string;
  type: DocType;
  number: string | null; // null while draft; server-assigned on issue
  clientId: string;
  jobCardId: string | null;
  quotationId: string | null;
  issueDate: ISODate | null;
  dueDate: ISODate | null;
  validUntil: ISODate | null;
  followUpDate: ISODate | null; // invoices: reminder date to chase payment, null when unset
  archivedAt?: string | null;
  revisionOfQuotationId?: string | null;
  reference: string; // device / serial / job reference text
  scope: string;
  workItems: WorkItem[]; // completed or proposed work
  intakeItems: IntakeItem[];
  diagnosticSections: DiagnosticSection[];
  authorization: Authorization;
  lines: LineItem[];
  taxCents: Cents;
  subtotalCents: Cents;
  totalCents: Cents;
  documentDiscountBasisPoints?: number;
  documentDiscountCents?: Cents;
  discountCents?: Cents;
  depositCents: Cents | null; // quotations
  payments: Payment[]; // invoices
  status: string; // stored status (see domain rules)
  terms: string;
  exclusions: string;
  turnaround: string;
  notes: string;
  folderPath: string | null; // client folder on disk, set by backend
  createdAt: string;
  updatedAt: string;
}


export type StockSource = 'purchase' | 'on_hand';
export type FreightAllocationBasis = 'value' | 'quantity' | 'weight' | 'equal';

export interface StockIntakeLineInput {
  description: string;
  quantity: number;
  unitCostCents: Cents;
  markupPercent: number;
  weightGrams?: number;
  serialNumbers?: string[];
  warrantyMonths?: number;
  warrantyTerms?: string;
}

export interface StockIntakeInput {
  source: StockSource;
  supplier: string;
  supplierId?: string;
  couriered: boolean;
  courierCostCents: Cents;
  courierAllocationBasis?: FreightAllocationBasis;
  items: StockIntakeLineInput[];
  /** Reuse this key when retrying the same intake after an uncertain network result. */
  idempotencyKey?: string;
}

export interface StockItem {
  id: string;
  intakeId: string;
  source: StockSource;
  supplier: string;
  supplierId: string;
  couriered: boolean;
  courierCostCents: Cents;
  courierAllocationBasis: FreightAllocationBasis | 'mixed';
  description: string;
  weightGrams: number;
  quantityReceived: number;
  quantityAvailable: number;
  unitCostCents: Cents;
  markupPercent: number;
  courierAllocatedCents: Cents;
  createdAt: string;
  serialTrackingEnabled: boolean;
}

export interface Supplier {
  id: string;
  name: string;
  contactPerson: string;
  phone: string;
  email: string;
  website: string;
  accountNumber: string;
  vatNumber: string;
  address: string;
  paymentTermsDays: number;
  leadTimeDays: number;
  notes: string;
  archivedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface CourierService {
  id: string;
  courierId: string;
  name: string;
  pricingModel: 'flat' | 'per_kg' | 'per_km' | 'zone' | 'percent_value' | 'manual';
  baseCents: Cents;
  perKgCents: Cents;
  perKmCents: Cents;
  minimumCents: Cents;
  freeOverCents: Cents | null;
  fuelSurchargePercent: number;
  zone: string;
  notes: string;
  archivedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface Courier {
  id: string;
  name: string;
  phone: string;
  email: string;
  accountNumber: string;
  trackingUrl: string;
  notes: string;
  archivedAt: string | null;
  createdAt: string;
  updatedAt: string;
  services: CourierService[];
}

export type SupplierInput = Omit<Supplier, 'id' | 'archivedAt' | 'createdAt' | 'updatedAt'>;
export type CourierInput = Omit<Courier, 'id' | 'archivedAt' | 'createdAt' | 'updatedAt' | 'services'>;
export type CourierServiceInput = Omit<CourierService, 'id' | 'courierId' | 'archivedAt' | 'createdAt' | 'updatedAt'>;


export type PurchaseStatus = 'draft' | 'ordered' | 'partially_received' | 'received' | 'cancelled';
export type PurchaseShipmentStatus = 'booked' | 'in_transit' | 'delivered' | 'exception' | 'cancelled';

export interface PurchaseLineInput {
  description: string;
  quantity: number;
  unitCostCents: Cents;
  markupPercent: number;
  weightGrams?: number;
  notes: string;
}

export interface PurchaseInput {
  supplierId: string;
  supplierInvoiceNumber: string;
  orderDate: ISODate;
  expectedDate: ISODate | null;
  notes: string;
  lines: PurchaseLineInput[];
}

export interface PurchaseUpdateInput {
  supplierInvoiceNumber: string;
  expectedDate: ISODate | null;
  notes: string;
}

export interface PurchaseLine {
  id: string;
  purchaseId: string;
  description: string;
  quantityOrdered: number;
  quantityReceived: number;
  unitCostCents: Cents;
  markupPercent: number;
  weightGrams: number;
  notes: string;
}

export interface Purchase {
  id: string;
  supplierId: string;
  supplierName: string;
  reference: string;
  supplierInvoiceNumber: string;
  orderDate: ISODate;
  expectedDate: ISODate | null;
  status: PurchaseStatus;
  currency: 'ZAR';
  notes: string;
  lines: PurchaseLine[];
  totalCents: Cents;
  createdAt: string;
  updatedAt: string;
}

export interface PurchaseReceiptLineInput {
  lineId: string;
  quantity: number;
}

export interface PurchaseReceiptLine {
  id: string;
  purchaseLineId: string;
  description: string;
  quantity: number;
  stockItemId: string;
}

export interface PurchaseReceipt {
  id: string;
  receivedAt: string;
  lines: PurchaseReceiptLine[];
}

export interface PurchaseReceiptResult {
  receiptId: string;
  receivedAt: string;
  purchase: Purchase;
  items: StockItem[];
}

export interface ReceivePurchaseInput {
  lines: PurchaseReceiptLineInput[];
}

export interface PurchaseShipmentLineInput { receiptLineId: string; quantity: number; }

export interface PurchaseShipmentInput {
  receiptId: string;
  courierId: string;
  courierServiceId?: string | null;
  waybill: string;
  shippedAt?: ISODate | null;
  expectedAt?: ISODate | null;
  chargeCents: Cents;
  allocationBasis?: FreightAllocationBasis;
  notes: string;
  lines?: PurchaseShipmentLineInput[];
}

export interface PurchaseShipmentParcelInput {
  courierId: string;
  courierServiceId?: string | null;
  waybill: string;
  shippedAt?: ISODate | null;
  expectedAt?: ISODate | null;
  chargeCents: Cents;
  allocationBasis?: FreightAllocationBasis;
  notes: string;
  lines: PurchaseShipmentLineInput[];
}

export interface PurchaseShipmentEvent {
  id: string;
  fromStatus: PurchaseShipmentStatus | null;
  toStatus: PurchaseShipmentStatus;
  note: string;
  occurredAt: string;
}

export interface PurchaseShipmentAllocation {
  stockItemId: string;
  description: string;
  quantity: number;
  allocatedCents: Cents;
  allocationBasis: FreightAllocationBasis | 'mixed';
  allocationWeight: number;
}

export interface PurchaseShipmentParcelLine {
  receiptLineId: string;
  stockItemId: string;
  description: string;
  quantity: number;
}

export interface PurchaseShipmentParcel {
  id: string;
  shipmentId: string;
  isPrimary: boolean;
  courierId: string;
  courierName: string;
  courierServiceId: string | null;
  courierService: string | null;
  trackingUrl: string;
  waybill: string;
  status: PurchaseShipmentStatus;
  shippedAt: ISODate | null;
  expectedAt: ISODate | null;
  deliveredAt: string | null;
  chargeCents: Cents;
  allocationBasis: FreightAllocationBasis;
  notes: string;
  createdAt: string;
  updatedAt: string;
  lines: PurchaseShipmentParcelLine[];
  events: PurchaseShipmentEvent[];
  allocations: PurchaseShipmentAllocation[];
}


export type SupplierInvoiceStatus = 'unpaid' | 'partially_paid' | 'paid' | 'voided';
export type SupplierPaymentMethod = 'Cash' | 'EFT' | 'Card' | 'SnapScan' | 'Zapper' | 'Other';

export interface SupplierInvoiceInput {
  invoiceNumber: string;
  invoiceDate: ISODate;
  dueDate: ISODate;
  subtotalCents: Cents;
  taxCents: Cents;
  notes: string;
}

export interface SupplierInvoiceReconciliationLineInput {
  purchaseLineId: string;
  description: string;
  quantity: number;
  subtotalCents: Cents;
  taxCents: Cents;
}
export interface SupplierInvoiceReconciliationInput { lines: SupplierInvoiceReconciliationLineInput[]; }
export interface SupplierInvoiceReconciliationLine extends SupplierInvoiceReconciliationLineInput {
  id: string;
  orderedQuantity: number;
  receivedQuantity: number;
  previouslyBilledQuantity: number;
  purchaseUnitCostCents: Cents;
  unitPriceVarianceCents: Cents;
  notYetReceivedQuantity: number;
}
export interface SupplierInvoiceReconciliation {
  id: string;
  supplierInvoiceId: string;
  reconciledAt: string;
  lines: SupplierInvoiceReconciliationLine[];
}

export interface SupplierPaymentInput {
  date: ISODate;
  amountCents: Cents;
  method: SupplierPaymentMethod;
  reference: string;
  notes: string;
}

export type SupplierReturnStatus = 'requested' | 'approved' | 'dispatched' | 'accepted' | 'credited' | 'rejected' | 'cancelled';
export interface SupplierReturnInput { stockItemId: string; supplierInvoiceId?: string; quantity: number; reason: string; }
export interface SupplierReturnCreditInput { creditNoteId: string; amountCents: Cents; }
export interface SupplierReturnEvent { id: string; fromStatus: SupplierReturnStatus | null; toStatus: SupplierReturnStatus; note: string; occurredAt: string; }
export interface SupplierReturn {
  id: string; stockItemId: string; stockItemDescription: string; supplierId: string; supplierName: string;
  supplierInvoiceId: string | null; quantity: number; expectedCreditCents: Cents; reason: string; status: SupplierReturnStatus;
  creditNoteId: string | null; creditNoteNumber: string | null; creditAmountCents: Cents; createdAt: string; updatedAt: string; events: SupplierReturnEvent[];
}
export type SupplierReturnDispatchStatus = 'booked' | 'collected' | 'in_transit' | 'delivered' | 'exception' | 'cancelled';
export type SupplierReturnDispatchProofType = 'dispatch' | 'receipt';
export interface SupplierReturnDispatchInput { courierId: string; courierServiceId?: string; waybill: string; expectedDeliveryAt?: string; notes?: string; }
export interface SupplierReturnDispatchEvent { id: string; fromStatus: SupplierReturnDispatchStatus | null; toStatus: SupplierReturnDispatchStatus; note: string; occurredAt: string; }
export interface SupplierReturnDispatchProof { id: string; dispatchId: string; proofType: SupplierReturnDispatchProofType; originalFilename: string; mimeType: string; sizeBytes: number; sha256: string; uploadedAt: string; }
export interface SupplierReturnDispatch { id: string; supplierReturnId: string; courierId: string; courierName: string; courierServiceId: string | null; courierServiceName: string | null; waybill: string; status: SupplierReturnDispatchStatus; bookedAt: string; dispatchedAt: string | null; expectedDeliveryAt: string | null; deliveredAt: string | null; notes: string; createdAt: string; updatedAt: string; events: SupplierReturnDispatchEvent[]; proofs: SupplierReturnDispatchProof[]; }

export interface SupplierCreditNoteInput {
  creditNoteNumber: string;
  creditDate: ISODate;
  subtotalCents: Cents;
  taxCents: Cents;
  reason: string;
}

export interface SupplierCreditNote {
  id: string;
  supplierInvoiceId: string;
  supplierId: string;
  purchaseId: string;
  creditNoteNumber: string;
  creditDate: ISODate;
  subtotalCents: Cents;
  taxCents: Cents;
  totalCents: Cents;
  reason: string;
  createdAt: string;
}

export interface SupplierPaymentReversalInput {
  date: ISODate;
  amountCents: Cents;
  reason: string;
}

export interface SupplierPaymentReversal {
  id: string;
  supplierPaymentId: string;
  supplierInvoiceId: string;
  supplierId: string;
  date: ISODate;
  amountCents: Cents;
  reason: string;
  createdAt: string;
}

export interface SupplierPayment {
  id: string;
  supplierInvoiceId: string;
  supplierId: string;
  date: ISODate;
  amountCents: Cents;
  method: SupplierPaymentMethod;
  reference: string;
  notes: string;
  createdAt: string;
  paymentBatchId?: string;
  paymentBatchReference?: string;
  reversedCents: Cents;
  reversals: SupplierPaymentReversal[];
}

export interface SupplierPaymentBatchAllocationInput {
  supplierInvoiceId: string;
  amountCents: Cents;
}
export interface SupplierPaymentBatchInput {
  date: ISODate;
  method: SupplierPaymentMethod;
  reference: string;
  notes: string;
  allocations: SupplierPaymentBatchAllocationInput[];
}
export interface SupplierPaymentBatchAllocation {
  id: string;
  paymentBatchId: string;
  supplierPaymentId: string;
  supplierInvoiceId: string;
  invoiceNumber: string;
  purchaseReference: string;
  amountCents: Cents;
  createdAt: string;
}
export interface SupplierPaymentBatch {
  id: string;
  supplierId: string;
  supplierName: string;
  date: ISODate;
  totalAmountCents: Cents;
  method: SupplierPaymentMethod;
  reference: string;
  notes: string;
  status: 'posted';
  createdAt: string;
  allocations: SupplierPaymentBatchAllocation[];
}

export interface SupplierInvoiceEvent {
  id: string;
  supplierInvoiceId: string;
  fromStatus: SupplierInvoiceStatus | null;
  toStatus: SupplierInvoiceStatus;
  note: string;
  occurredAt: string;
}


export interface SupplierInvoiceDocument {
  id: string;
  supplierInvoiceId: string;
  supplierId: string;
  purchaseId: string;
  originalFilename: string;
  mimeType: string;
  sizeBytes: number;
  sha256: string;
  uploadedAt: string;
}

export interface SupplierPaymentProof {
  id: string;
  supplierPaymentId: string;
  supplierInvoiceId: string;
  supplierId: string;
  purchaseId: string;
  originalFilename: string;
  mimeType: string;
  sizeBytes: number;
  sha256: string;
  uploadedAt: string;
}

export interface SupplierInvoice {
  id: string;
  supplierId: string;
  supplierName: string;
  purchaseId: string;
  purchaseReference: string;
  invoiceNumber: string;
  invoiceDate: ISODate;
  dueDate: ISODate;
  currency: 'ZAR';
  subtotalCents: Cents;
  taxCents: Cents;
  totalCents: Cents;
  paidCents: Cents;
  creditedCents: Cents;
  balanceCents: Cents;
  status: SupplierInvoiceStatus;
  notes: string;
  voidReason: string;
  createdAt: string;
  updatedAt: string;
  payments: SupplierPayment[];
  events: SupplierInvoiceEvent[];
  creditNotes: SupplierCreditNote[];
}

export interface PurchaseShipment {
  id: string;
  purchaseId: string;
  receiptId: string;
  courierId: string;
  courierName: string;
  courierServiceId: string | null;
  courierService: string | null;
  trackingUrl: string;
  waybill: string;
  status: PurchaseShipmentStatus;
  shippedAt: ISODate | null;
  expectedAt: ISODate | null;
  deliveredAt: string | null;
  chargeCents: Cents;
  allocationBasis: FreightAllocationBasis | 'mixed';
  notes: string;
  createdAt: string;
  updatedAt: string;
  events: PurchaseShipmentEvent[];
  allocations: PurchaseShipmentAllocation[];
  parcels: PurchaseShipmentParcel[];
}

export type StockAdjustmentKind = 'damaged' | 'lost' | 'internal_use' | 'stock_count';

export interface StockAdjustmentInput {
  kind: StockAdjustmentKind;
  quantityDelta: number;
  reason: string;
  idempotencyKey: string;
}

export interface StockAdjustment {
  id: string;
  stockItemId: string;
  kind: StockAdjustmentKind;
  quantityDelta: number;
  quantityBefore: number;
  quantityAfter: number;
  reason: string;
  createdAt: string;
}

export interface StockAdjustmentResult {
  adjustment: StockAdjustment;
  item: StockItem;
}

export type StockReservationStatus = 'reserved' | 'converted' | 'released' | 'expired';
export interface StockReservationInput { stockItemId: string; clientId: string; jobCardId?: string; quantity: number; reason: string; expiresAt?: string; }
export interface StockReservationEvent { id: string; fromStatus: StockReservationStatus | null; toStatus: StockReservationStatus; note: string; occurredAt: string; }
export interface StockReservation {
  id: string; stockItemId: string; itemDescription: string; clientId: string; clientName: string;
  jobCardId: string | null; jobCardNumber: string | null; quantity: number; reason: string;
  expiresAt: string | null; status: StockReservationStatus; allocationId: string | null;
  createdAt: string; updatedAt: string; events: StockReservationEvent[];
}
export interface StockReservationConversionResult { reservation: StockReservation; allocation: StockAllocationResult; }

export type StockSerialStatus = 'available' | 'allocated' | 'return_reserved' | 'returned';
export type StockWarrantyStatus = 'none' | 'open' | 'in_repair' | 'repaired' | 'replaced' | 'failed' | 'closed';
export type StockSerialEventType = 'received' | 'allocated' | 'allocation_reversed' | 'supplier_return_reserved' | 'supplier_return_dispatched' | 'supplier_return_cancelled' | 'supplier_return_rejected' | 'warranty_claim_opened' | 'repair_sent' | 'repair_returned' | 'replacement_received' | 'failed' | 'warranty_closed' | 'note';
export interface StockSerialEvent { id: string; eventType: StockSerialEventType; fromStatus: StockSerialStatus | null; toStatus: StockSerialStatus; fromWarrantyStatus: StockWarrantyStatus | null; toWarrantyStatus: StockWarrantyStatus; note: string; relatedSerialId: string | null; occurredAt: string; }
export interface StockSerial { id: string; stockItemId: string; itemDescription: string; serialNumber: string; status: StockSerialStatus; allocationId: string | null; warrantyStart: string | null; warrantyEnd: string | null; warrantyTerms: string; warrantyStatus: StockWarrantyStatus; createdAt: string; updatedAt: string; events: StockSerialEvent[]; }
export interface StockSerialEventInput { eventType: StockSerialEventType; note: string; relatedSerialId?: string; }

export interface StockAllocationResult {
  allocationId?: string;
  item: StockItem;
  document: Doc;
  quantityAssigned: number;
}

export interface StockAllocation {
  id: string;
  itemId: string;
  itemDescription: string;
  clientId: string;
  clientName: string;
  quantity: number;
  courierCostCents: Cents;
  invoiceId: string;
  invoiceNumber: string | null;
  createdAt: string;
  reversedAt: string | null;
}

export interface StockAllocationReversalResult {
  allocationId: string;
  item: StockItem;
  document: Doc;
  reversedAt: string;
}

export interface ActionApproval {
  id: string;
  action: string;
  targetId: string;
  summary: string;
  payload: Record<string, unknown>;
  targetSnapshot: Record<string, unknown>;
  status: string;
  createdAt: string;
  expiresAt: string;
  decidedAt?: string;
  reconciliation?: {
    outcome: 'confirmed_executed' | 'confirmed_not_executed';
    explanation: string;
    reconciledAt: string;
    operatorOrigin: string;
  };
}

export interface DocumentRevision {
  id: string;
  documentId: string;
  recordedAt: string;
  snapshot: Doc;
}

export interface Settings {
  businessName: string;
  person: string;
  phone: string;
  email: string;
  location: string;
  bankName: string;
  accountHolder: string;
  accountNumber: string;
  branchCode: string;
  taxRate: number; // 0 = non-VAT vendor
  defaultTermsDays: number;
  quoteValidityDays: number;
  backupEnabled: boolean;
  backupDirectory: string;
  backupIntervalDays: number;
  backupRetentionCount: number;
  companyLogo?: string;
  technicianSignatureImage?: string;
}

export interface Storage {
  dataDir: string;
  dbPath: string;
  clientsDir: string;
  templatesDir: string;
}

export interface DataImportResult {
  kind: "database" | "full-profile";
  destination: string;
  dataDir: string;
  clientsDir: string;
  templatesDir: string;
  databasePath?: string;
  sourceVersion?: number;
  targetVersion?: number;
  message: string;
}

export interface BackupStatus {
  enabled: boolean;
  running: boolean;
  lastAttemptAt?: string;
  lastSuccessAt?: string;
  nextRunAt?: string;
  lastBackup?: string;
  lastError?: string;
  retainedCount: number;
}

export interface Capabilities {
  docx: boolean;
  pdf: boolean;
  revealInFolder: boolean;
}

export interface DashboardSummary {
  year: number;
  totals: {
    invoicedCents: Cents;
    paidCents: Cents;
    outstandingCents: Cents;
    overdueCents: Cents;
  };
  statusCounts: Record<string, number>; // draft, sent, partially_paid, paid, overdue, cancelled
  attention: {
    followUpsDue: number;
    dueNext7Count: number;
    dueNext7Cents: Cents;
  };
  ageing: {
    d1_30: Cents;
    d31_60: Cents;
    d61_90: Cents;
    d90plus: Cents;
  };
  monthly: {
    month: number; // 1-12
    jobs: number;
    invoicedCents: Cents;
    paidCents: Cents;
    outstandingCents: Cents;
  }[]; // 12 rows
  nextNumbers: {
    jobcard: string;
    quotation: string;
    invoice: string;
  };
}

export interface ApiErrorResponse {
  error: {
    code: string;
    message: string;
    fields?: Record<string, string>;
  };
}

export class ApiError extends Error {
  code: string;
  status: number;
  fields?: Record<string, string>;

  constructor(status: number, code: string, message: string, fields?: Record<string, string>) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}
