import { z } from 'zod';
import {
  ApiClient,
  CreateClientInput,
  CreateDraftInput,
  AddPaymentInput,
  DocumentFilters,
} from './client.ts';
import {
  Client,
  Doc,
  Settings,
  Storage,
  Capabilities,
  DashboardSummary,
  ActionApproval,
  ApiError,
  ISODate,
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

// Zod schemas for runtime response validation
const ClientSchema = z.object({
  id: z.string(),
  name: z.string(),
  contact: z.string(),
  phone: z.string(),
  email: z.string(),
  address: z.string(),
  notes: z.string(),
});

const ClientDuplicateMatchSchema = z.object({
  client: ClientSchema,
  archived: z.boolean(),
  reasons: z.array(z.string()),
});

const LineItemSchema = z.object({
  description: z.string(),
  detail: z.string().optional(),
  qty: z.number(),
  unitPriceCents: z.number(),
  totalCents: z.number(),
  discountBasisPoints:z.number().int().min(0).max(10000).default(0),
  discountCents:z.number().default(0),
  serviceId: z.string().optional(),
  serviceCode: z.string().optional(),
  priceBasis: z.enum(['fixed', 'from', 'per_unit']).optional(),
  cataloguePriceCents: z.number().optional(),
});

const PaymentProofSchema = z.object({
  id: z.string(), paymentId: z.string(), originalFilename: z.string(), mimeType: z.string(),
  sizeBytes: z.number(), sha256: z.string(), uploadedAt: z.string(),
});
const PaymentReversalSchema=z.object({id:z.string(),date:z.string(),amountCents:z.number(),reason:z.string(),createdAt:z.string()});
const PaymentSchema = z.object({
  id: z.string(),
  date: z.string(),
  amountCents: z.number(),
  reversedCents:z.number().default(0),
  method: z.string(),
  reference: z.string(),
  proofs: z.array(PaymentProofSchema).default([]),
  reversals:z.array(PaymentReversalSchema).default([]),
});

const WorkItemSchema = z.object({
  title: z.string(),
  detail: z.string(),
});

const IntakeItemSchema = z.object({
  label: z.string(),
  value: z.string(),
});

const DiagnosticSectionSchema = z.object({
  title: z.string(),
  status: z.string(),
  details: z.string(),
});

const AuthorizationSchema = z.object({
  technicianSignature: z.string(),
  technicianDate: z.string(),
  clientSignature: z.string(),
  clientDate: z.string(),
});

const DocSchema = z.object({
  id: z.string(),
  type: z.enum(['quotation', 'invoice', 'jobcard']),
  number: z.string().nullable(),
  clientId: z.string(),
  jobCardId: z.string().nullable(),
  quotationId: z.string().nullable(),
  issueDate: z.string().nullable(),
  dueDate: z.string().nullable(),
  validUntil: z.string().nullable(),
  followUpDate: z.string().nullable(),
  archivedAt: z.string().nullable().optional(),
  revisionOfQuotationId: z.string().nullable().optional(),
  reference: z.string(),
  scope: z.string(),
  workItems: z.array(WorkItemSchema),
  intakeItems: z.array(IntakeItemSchema),
  diagnosticSections: z.array(DiagnosticSectionSchema),
  authorization: AuthorizationSchema,
  lines: z.array(LineItemSchema),
  taxCents: z.number(),
  subtotalCents: z.number(),
  totalCents: z.number(),
  documentDiscountBasisPoints:z.number().int().min(0).max(10000).default(0),
  documentDiscountCents:z.number().default(0),
  discountCents:z.number().default(0),
  depositCents: z.number().nullable(),
  payments: z.array(PaymentSchema),
  status: z.string(),
  terms: z.string(),
  exclusions: z.string(),
  turnaround: z.string(),
  notes: z.string(),
  folderPath: z.string().nullable(),
  createdAt: z.string(),
  updatedAt: z.string(),
});


const StockItemSchema = z.object({
  id: z.string(),
  intakeId: z.string(),
  source: z.enum(['purchase', 'on_hand']),
  supplier: z.string(),
  supplierId: z.string(),
  couriered: z.boolean(),
  courierCostCents: z.number(),
  courierAllocationBasis: z.enum(['value', 'quantity', 'weight', 'equal', 'mixed']),
  description: z.string(),
  weightGrams: z.number().int().nonnegative(),
  quantityReceived: z.number().int(),
  quantityAvailable: z.number().int(),
  unitCostCents: z.number(),
  markupPercent: z.number().int().min(8).max(10),
  courierAllocatedCents: z.number(),
  createdAt: z.string(),
  serialTrackingEnabled: z.boolean(),
});

const SupplierSchema = z.object({
  id: z.string(), name: z.string(), contactPerson: z.string(), phone: z.string(), email: z.string(),
  website: z.string(), accountNumber: z.string(), vatNumber: z.string(), address: z.string(),
  paymentTermsDays: z.number().int(), leadTimeDays: z.number().int(), notes: z.string(),
  archivedAt: z.string().nullable(), createdAt: z.string(), updatedAt: z.string(),
});

const CourierServiceSchema = z.object({
  id: z.string(), courierId: z.string(), name: z.string(),
  pricingModel: z.enum(['flat', 'per_kg', 'per_km', 'zone', 'percent_value', 'manual']),
  baseCents: z.number(), perKgCents: z.number(), perKmCents: z.number(), minimumCents: z.number(),
  freeOverCents: z.number().nullable(), fuelSurchargePercent: z.number(), zone: z.string(), notes: z.string(),
  archivedAt: z.string().nullable(), createdAt: z.string(), updatedAt: z.string(),
});

const CourierSchema = z.object({
  id: z.string(), name: z.string(), phone: z.string(), email: z.string(), accountNumber: z.string(),
  trackingUrl: z.string(), notes: z.string(), archivedAt: z.string().nullable(),
  createdAt: z.string(), updatedAt: z.string(), services: z.array(CourierServiceSchema),
});


const PurchaseLineSchema = z.object({
  id: z.string(), purchaseId: z.string(), description: z.string(),
  quantityOrdered: z.number().int(), quantityReceived: z.number().int(),
  unitCostCents: z.number(), markupPercent: z.number().int(), weightGrams: z.number().int().nonnegative(), notes: z.string(),
});
const PurchaseSchema = z.object({
  id: z.string(), supplierId: z.string(), supplierName: z.string(), reference: z.string(),
  supplierInvoiceNumber: z.string(), orderDate: z.string(), expectedDate: z.string().nullable(),
  status: z.enum(['draft', 'ordered', 'partially_received', 'received', 'cancelled']),
  currency: z.literal('ZAR'), notes: z.string(), lines: z.array(PurchaseLineSchema),
  totalCents: z.number(), createdAt: z.string(), updatedAt: z.string(),
});
const PurchaseReceiptSchema = z.object({
  id: z.string(), receivedAt: z.string(),
  lines: z.array(z.object({
    id: z.string(), purchaseLineId: z.string(), description: z.string(),
    quantity: z.number().int(), stockItemId: z.string(),
  })),
});
const PurchaseReceiptResultSchema = z.object({
  receiptId: z.string(), receivedAt: z.string(), purchase: PurchaseSchema, items: z.array(StockItemSchema),
});
const PurchaseShipmentStatusSchema = z.enum(['booked', 'in_transit', 'delivered', 'exception', 'cancelled']);
const FreightAllocationBasisSchema = z.enum(['value', 'quantity', 'weight', 'equal']);
const PurchaseShipmentEventSchema = z.object({
  id: z.string(), fromStatus: PurchaseShipmentStatusSchema.nullable(), toStatus: PurchaseShipmentStatusSchema,
  note: z.string(), occurredAt: z.string(),
});
const PurchaseShipmentAllocationSchema = z.object({
  stockItemId: z.string(), description: z.string(), quantity: z.number().int(), allocatedCents: z.number(),
  allocationBasis: z.enum(['value', 'quantity', 'weight', 'equal', 'mixed']), allocationWeight: z.number().int(),
});
const PurchaseShipmentParcelSchema = z.object({
  id: z.string(), shipmentId: z.string(), isPrimary: z.boolean(), courierId: z.string(), courierName: z.string(),
  courierServiceId: z.string().nullable(), courierService: z.string().nullable(), trackingUrl: z.string(), waybill: z.string(),
  status: PurchaseShipmentStatusSchema, shippedAt: z.string().nullable(), expectedAt: z.string().nullable(),
  deliveredAt: z.string().nullable(), chargeCents: z.number(), allocationBasis: FreightAllocationBasisSchema,
  notes: z.string(), createdAt: z.string(), updatedAt: z.string(),
  lines: z.array(z.object({ receiptLineId: z.string(), stockItemId: z.string(), description: z.string(), quantity: z.number().int() })),
  events: z.array(PurchaseShipmentEventSchema), allocations: z.array(PurchaseShipmentAllocationSchema),
});
const PurchaseShipmentSchema = z.object({
  id: z.string(), purchaseId: z.string(), receiptId: z.string(), courierId: z.string(),
  courierName: z.string(), courierServiceId: z.string().nullable(), courierService: z.string().nullable(),
  trackingUrl: z.string(), waybill: z.string(), status: PurchaseShipmentStatusSchema,
  shippedAt: z.string().nullable(), expectedAt: z.string().nullable(), deliveredAt: z.string().nullable(),
  chargeCents: z.number(), allocationBasis: z.enum(['value', 'quantity', 'weight', 'equal', 'mixed']),
  notes: z.string(), createdAt: z.string(), updatedAt: z.string(),
  events: z.array(PurchaseShipmentEventSchema), allocations: z.array(PurchaseShipmentAllocationSchema),
  parcels: z.array(PurchaseShipmentParcelSchema),
});


const SupplierInvoiceSchema = z.object({
  id: z.string(), supplierId: z.string(), supplierName: z.string(), purchaseId: z.string(),
  purchaseReference: z.string(), invoiceNumber: z.string(), invoiceDate: z.string(), dueDate: z.string(),
  currency: z.literal('ZAR'), subtotalCents: z.number(), taxCents: z.number(), totalCents: z.number(),
  paidCents: z.number(), creditedCents: z.number(), balanceCents: z.number(),
  status: z.enum(['unpaid', 'partially_paid', 'paid', 'voided']), notes: z.string(), voidReason: z.string(),
  createdAt: z.string(), updatedAt: z.string(),
  payments: z.array(z.object({
    id: z.string(), supplierInvoiceId: z.string(), supplierId: z.string(), date: z.string(),
    amountCents: z.number(), method: z.enum(['Cash', 'EFT', 'Card', 'SnapScan', 'Zapper', 'Other']),
    reference: z.string(), notes: z.string(), createdAt: z.string(), paymentBatchId: z.string().optional(), paymentBatchReference: z.string().optional(), reversedCents: z.number(),
    reversals: z.array(z.object({
      id: z.string(), supplierPaymentId: z.string(), supplierInvoiceId: z.string(), supplierId: z.string(),
      date: z.string(), amountCents: z.number(), reason: z.string(), createdAt: z.string(),
    })),
  })),
  creditNotes: z.array(z.object({
    id: z.string(), supplierInvoiceId: z.string(), supplierId: z.string(), purchaseId: z.string(),
    creditNoteNumber: z.string(), creditDate: z.string(), subtotalCents: z.number(), taxCents: z.number(),
    totalCents: z.number(), reason: z.string(), createdAt: z.string(),
  })),
  events: z.array(z.object({
    id: z.string(), supplierInvoiceId: z.string(),
    fromStatus: z.enum(['unpaid', 'partially_paid', 'paid', 'voided']).nullable(),
    toStatus: z.enum(['unpaid', 'partially_paid', 'paid', 'voided']),
    note: z.string(), occurredAt: z.string(),
  })),
});


const SupplierReturnStatusSchema = z.enum(['requested','approved','dispatched','accepted','credited','rejected','cancelled']);
const SupplierReturnSchema = z.object({
  id:z.string(),stockItemId:z.string(),stockItemDescription:z.string(),supplierId:z.string(),supplierName:z.string(),
  supplierInvoiceId:z.string().nullable(),quantity:z.number().int(),expectedCreditCents:z.number(),reason:z.string(),status:SupplierReturnStatusSchema,
  creditNoteId:z.string().nullable(),creditNoteNumber:z.string().nullable(),creditAmountCents:z.number(),createdAt:z.string(),updatedAt:z.string(),
  events:z.array(z.object({id:z.string(),fromStatus:SupplierReturnStatusSchema.nullable(),toStatus:SupplierReturnStatusSchema,note:z.string(),occurredAt:z.string()})),
});
const SupplierReturnDispatchStatusSchema=z.enum(['booked','collected','in_transit','delivered','exception','cancelled']);
const SupplierReturnDispatchProofSchema=z.object({id:z.string(),dispatchId:z.string(),proofType:z.enum(['dispatch','receipt']),originalFilename:z.string(),mimeType:z.string(),sizeBytes:z.number(),sha256:z.string(),uploadedAt:z.string()});
const SupplierReturnDispatchSchema=z.object({id:z.string(),supplierReturnId:z.string(),courierId:z.string(),courierName:z.string(),courierServiceId:z.string().nullable(),courierServiceName:z.string().nullable(),waybill:z.string(),status:SupplierReturnDispatchStatusSchema,bookedAt:z.string(),dispatchedAt:z.string().nullable(),expectedDeliveryAt:z.string().nullable(),deliveredAt:z.string().nullable(),notes:z.string(),createdAt:z.string(),updatedAt:z.string(),events:z.array(z.object({id:z.string(),fromStatus:SupplierReturnDispatchStatusSchema.nullable(),toStatus:SupplierReturnDispatchStatusSchema,note:z.string(),occurredAt:z.string()})),proofs:z.array(SupplierReturnDispatchProofSchema)});

const SupplierPaymentBatchSchema = z.object({
  id: z.string(), supplierId: z.string(), supplierName: z.string(), date: z.string(),
  totalAmountCents: z.number(), method: z.enum(['Cash', 'EFT', 'Card', 'SnapScan', 'Zapper', 'Other']),
  reference: z.string(), notes: z.string(), status: z.literal('posted'), createdAt: z.string(),
  allocations: z.array(z.object({
    id: z.string(), paymentBatchId: z.string(), supplierPaymentId: z.string(), supplierInvoiceId: z.string(),
    invoiceNumber: z.string(), purchaseReference: z.string(), amountCents: z.number(), createdAt: z.string(),
  })),
});

const SupplierInvoiceReconciliationSchema = z.object({
  id: z.string(), supplierInvoiceId: z.string(), reconciledAt: z.string(),
  lines: z.array(z.object({
    id: z.string(), purchaseLineId: z.string(), description: z.string(), quantity: z.number().int(),
    subtotalCents: z.number(), taxCents: z.number(), orderedQuantity: z.number().int(),
    receivedQuantity: z.number().int(), previouslyBilledQuantity: z.number().int(),
    purchaseUnitCostCents: z.number(), unitPriceVarianceCents: z.number(), notYetReceivedQuantity: z.number().int(),
  })),
});

const SupplierInvoiceDocumentSchema = z.object({
  id: z.string(), supplierInvoiceId: z.string(), supplierId: z.string(), purchaseId: z.string(),
  originalFilename: z.string(), mimeType: z.string(), sizeBytes: z.number(), sha256: z.string(), uploadedAt: z.string(),
});
const SupplierPaymentProofSchema = z.object({
  id: z.string(), supplierPaymentId: z.string(), supplierInvoiceId: z.string(), supplierId: z.string(), purchaseId: z.string(),
  originalFilename: z.string(), mimeType: z.string(), sizeBytes: z.number(), sha256: z.string(), uploadedAt: z.string(),
});

const StockAllocationResultSchema = z.object({
  allocationId: z.string().optional(),
  item: StockItemSchema,
  document: DocSchema,
  quantityAssigned: z.number().int(),
});

const StockAllocationSchema = z.object({
  id: z.string(), itemId: z.string(), itemDescription: z.string(), clientId: z.string(), clientName: z.string(),
  quantity: z.number().int(), courierCostCents: z.number(), invoiceId: z.string(), invoiceNumber: z.string().nullable(),
  createdAt: z.string(), reversedAt: z.string().nullable(),
});

const StockAdjustmentSchema = z.object({ id: z.string(), stockItemId: z.string(), kind: z.enum(['damaged','lost','internal_use','stock_count']), quantityDelta: z.number().int(), quantityBefore: z.number().int(), quantityAfter: z.number().int(), reason: z.string(), createdAt: z.string() });

const StockAdjustmentResultSchema = z.object({ adjustment: StockAdjustmentSchema, item: StockItemSchema });
const StockReservationStatusSchema = z.enum(['reserved','converted','released','expired']);
const StockReservationSchema = z.object({
  id:z.string(),stockItemId:z.string(),itemDescription:z.string(),clientId:z.string(),clientName:z.string(),jobCardId:z.string().nullable(),jobCardNumber:z.string().nullable(),
  quantity:z.number().int(),reason:z.string(),expiresAt:z.string().nullable(),status:StockReservationStatusSchema,allocationId:z.string().nullable(),createdAt:z.string(),updatedAt:z.string(),
  events:z.array(z.object({id:z.string(),fromStatus:StockReservationStatusSchema.nullable(),toStatus:StockReservationStatusSchema,note:z.string(),occurredAt:z.string()})),
});
const StockReservationConversionResultSchema = z.object({ reservation: StockReservationSchema, allocation: StockAllocationResultSchema });
const StockSerialStatusSchema=z.enum(['available','allocated','return_reserved','returned']);
const StockWarrantyStatusSchema=z.enum(['none','open','in_repair','repaired','replaced','failed','closed']);
const StockSerialEventSchema=z.object({id:z.string(),eventType:z.enum(['received','allocated','allocation_reversed','supplier_return_reserved','supplier_return_dispatched','supplier_return_cancelled','supplier_return_rejected','warranty_claim_opened','repair_sent','repair_returned','replacement_received','failed','warranty_closed','note']),fromStatus:StockSerialStatusSchema.nullable(),toStatus:StockSerialStatusSchema,fromWarrantyStatus:StockWarrantyStatusSchema.nullable(),toWarrantyStatus:StockWarrantyStatusSchema,note:z.string(),relatedSerialId:z.string().nullable(),occurredAt:z.string()});
const StockSerialSchema=z.object({id:z.string(),stockItemId:z.string(),itemDescription:z.string(),serialNumber:z.string(),status:StockSerialStatusSchema,allocationId:z.string().nullable(),warrantyStart:z.string().nullable(),warrantyEnd:z.string().nullable(),warrantyTerms:z.string(),warrantyStatus:StockWarrantyStatusSchema,createdAt:z.string(),updatedAt:z.string(),events:z.array(StockSerialEventSchema)});

const StockAllocationReversalResultSchema = z.object({
  allocationId: z.string(), item: StockItemSchema, document: DocSchema, reversedAt: z.string(),
});

const ServiceCategorySchema = z.object({
  key: z.string(),
  label: z.string(),
  sortOrder: z.number(),
});

const ServiceUsageSchema = z.object({ serviceId: z.string(), count: z.number().int(), lastUsedAt: z.string() });
const ServicePriceHistorySchema = z.object({ id: z.string(), priceBasis: z.enum(['fixed','from','custom','per_unit']), priceCents: z.number().nullable(), changedAt: z.string(), note: z.string() });

const CatalogueServiceSchema = z.object({
  id: z.string(),
  code: z.string(),
  name: z.string(),
  category: z.string(),
  deliveryMode: z.enum(['remote', 'onsite', 'workshop', 'hybrid']),
  priceBasis: z.enum(['fixed', 'from', 'custom', 'per_unit']),
  priceCents: z.number().nullable(),
  priceUnit: z.string(),
  durationText: z.string(),
  description: z.string(),
  outcome: z.string(),
  exclusions: z.string(),
  notes: z.string(),
  quoteRequired: z.boolean(),
  bookingAction: z.string(),
  sortOrder: z.number(),
  active: z.boolean(),
  createdAt: z.string(),
  updatedAt: z.string(),
});

const DocumentRevisionSchema = z.object({
  id: z.string(),
  documentId: z.string(),
  recordedAt: z.string(),
  snapshot: DocSchema,
});

const SettingsSchema = z.object({
  businessName: z.string(),
  person: z.string(),
  phone: z.string(),
  email: z.string(),
  location: z.string(),
  bankName: z.string(),
  accountHolder: z.string(),
  accountNumber: z.string(),
  branchCode: z.string(),
  taxRate: z.number(),
  defaultTermsDays: z.number(),
  quoteValidityDays: z.number(),
  backupEnabled: z.boolean(),
  backupDirectory: z.string(),
  backupIntervalDays: z.number(),
  backupRetentionCount: z.number(),
  companyLogo: z.string().optional(),
  technicianSignatureImage: z.string().optional(),
});

const StorageSchema = z.object({
  dataDir: z.string(),
  dbPath: z.string(),
  clientsDir: z.string(),
  templatesDir: z.string(),
});

const DataImportResultSchema = z.object({ kind:z.enum(["database","full-profile"]), destination:z.string(), dataDir:z.string(), clientsDir:z.string(), templatesDir:z.string(), databasePath:z.string().optional(), sourceVersion:z.number().optional(), targetVersion:z.number().optional(), message:z.string() });

const BackupStatusSchema = z.object({
  enabled: z.boolean(),
  running: z.boolean(),
  lastAttemptAt: z.string().optional(),
  lastSuccessAt: z.string().optional(),
  nextRunAt: z.string().optional(),
  lastBackup: z.string().optional(),
  lastError: z.string().optional(),
  retainedCount: z.number(),
});

const CapabilitiesSchema = z.object({
  docx: z.boolean(),
  pdf: z.boolean(),
  revealInFolder: z.boolean(),
});

const DashboardSummarySchema = z.object({
  year: z.number(),
  totals: z.object({
    invoicedCents: z.number(),
    paidCents: z.number(),
    outstandingCents: z.number(),
    overdueCents: z.number(),
  }),
  statusCounts: z.record(z.string(), z.number()),
  attention: z.object({
    followUpsDue: z.number(),
    dueNext7Count: z.number(),
    dueNext7Cents: z.number(),
  }),
  ageing: z.object({
    d1_30: z.number(),
    d31_60: z.number(),
    d61_90: z.number(),
    d90plus: z.number(),
  }),
  monthly: z.array(
    z.object({
      month: z.number(),
      jobs: z.number(),
      invoicedCents: z.number(),
      paidCents: z.number(),
      outstandingCents: z.number(),
    })
  ),
  nextNumbers: z.object({
    jobcard: z.string(),
    quotation: z.string(),
    invoice: z.string(),
  }),
});

const ContractDocumentSchema = z.object({
  id: z.string(), contractId: z.string(), kind: z.enum(['signed_contract', 'addendum', 'acceptance', 'other']), originalFilename: z.string(),
  mimeType: z.string(), sizeBytes: z.number(), sha256: z.string(), uploadedAt: z.string(),
});
const ContractSchema = z.object({
  id: z.string(), clientId: z.string(), clientName: z.string(), title: z.string(),
  status: z.enum(['draft', 'active', 'paused', 'ended', 'cancelled']),
  startDate: z.string(), endDate: z.string().nullable(),
  billingCycle: z.enum(['weekly', 'monthly', 'quarterly', 'annual', 'once_off']),
  billingDay: z.number().nullable(), amountCents: z.number(), description: z.string(), notes: z.string(),
  createdAt: z.string(), updatedAt: z.string(), documents: z.array(ContractDocumentSchema),
});
export class HttpApi implements ApiClient {
  private baseUrl: string;
  private token: string;

  constructor(baseUrl: string = '', token: string = '') {
    this.token = token;
    // Normalise base url to remove trailing slash
    const base = baseUrl ? baseUrl.replace(/\/$/, '') : '';
    this.baseUrl = `${base}/api/v1`;
  }

  private async request<T>(
    path: string,
    options: RequestInit = {},
    schema?: z.ZodType<T>
  ): Promise<T> {
    const url = `${this.baseUrl}${path}`;
    const suppliedHeaders = (options.headers as Record<string, string>) || {};
    const idempotencyKey = suppliedHeaders['Idempotency-Key'];
    if (idempotencyKey !== undefined && (idempotencyKey.trim() !== idempotencyKey || !/^[A-Za-z0-9._:-]{8,128}$/.test(idempotencyKey))) {
      throw new ApiError(400, 'VALIDATION_FAILED', 'Invalid idempotency key');
    }
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      ...(this.token ? { Authorization: `Bearer ${this.token}` } : {}),
      ...((options.headers as Record<string, string>) || {}),
    };

    const res = await fetch(url, { ...options, headers });

    if (!res.ok) {
      let errorBody: { error?: { code?: string; message?: string; fields?: Record<string, string> } } = {};
      try {
        errorBody = await res.json();
      } catch {
        // Ignored if non-json
      }
      const code = errorBody.error?.code || 'HTTP_ERROR';
      const message = errorBody.error?.message || `Request failed with status ${res.status}`;
      throw new ApiError(res.status, code, message, errorBody.error?.fields);
    }

    const data = await res.json();
    if (schema) {
      return schema.parse(data);
    }
    return data as T;
  }


  private async uploadFile<T>(path: string, file: File, schema: z.ZodType<T>, fields: Record<string,string> = {}): Promise<T> {
    const form = new FormData();
    form.append('file', file, file.name);
    for(const [key,value] of Object.entries(fields))form.append(key,value);
    const headers: Record<string, string> = {
      Accept: 'application/json',
      ...(this.token ? { Authorization: `Bearer ${this.token}` } : {}),
    };
    const res = await fetch(`${this.baseUrl}${path}`, { method: 'POST', headers, body: form });
    if (!res.ok) {
      let errorBody: { error?: { code?: string; message?: string; fields?: Record<string, string> } } = {};
      try { errorBody = await res.json(); } catch { /* Non-JSON response */ }
      throw new ApiError(res.status, errorBody.error?.code || 'UPLOAD_FAILED', errorBody.error?.message || 'Upload failed', errorBody.error?.fields);
    }
    return schema.parse(await res.json());
  }

  private async downloadFile(path: string): Promise<Blob> {
    const res = await fetch(`${this.baseUrl}${path}`, {
      method: 'GET',
      headers: this.token ? { Authorization: `Bearer ${this.token}` } : {},
    });
    if (!res.ok) {
      let errorBody: { error?: { code?: string; message?: string } } = {};
      try { errorBody = await res.json(); } catch { /* Non-JSON response */ }
      throw new ApiError(res.status, errorBody.error?.code || 'DOWNLOAD_FAILED', errorBody.error?.message || 'Download failed');
    }
    return res.blob();
  }

  async listContracts(filters: { status?: ContractStatus; clientId?: string } = {}): Promise<Contract[]> {
    const params = new URLSearchParams();
    if (filters.status) params.set('status', filters.status);
    if (filters.clientId) params.set('clientId', filters.clientId);
    const query = params.toString() ? '?' + params.toString() : '';
    return this.request('/contracts' + query, { method: 'GET' }, z.array(ContractSchema));
  }
  async getContract(id: string): Promise<Contract> {
    return this.request('/contracts/' + encodeURIComponent(id), { method: 'GET' }, ContractSchema);
  }
  async createContract(input: ContractInput): Promise<Contract> {
    const { idempotencyKey, ...body } = input;
    return this.request('/contracts', {
      method: 'POST',
      ...(idempotencyKey ? { headers: { 'Idempotency-Key': idempotencyKey } } : {}),
      body: JSON.stringify(body),
    }, ContractSchema);
  }
  async updateContract(id: string, input: ContractInput): Promise<Contract> {
    return this.request('/contracts/' + encodeURIComponent(id), { method: 'PUT', body: JSON.stringify(input) }, ContractSchema);
  }
  async setContractStatus(id: string, status: ContractStatus): Promise<Contract> {
    return this.request('/contracts/' + encodeURIComponent(id) + '/status', { method: 'POST', body: JSON.stringify({ status }) }, ContractSchema);
  }

  async listContractDocuments(contractId: string): Promise<ContractDocument[]> {
    return this.request('/contracts/' + encodeURIComponent(contractId) + '/documents', { method: 'GET' }, z.array(ContractDocumentSchema));
  }
  async uploadContractDocument(contractId: string, file: File, kind: ContractDocumentKind): Promise<ContractDocument> {
    const form = new FormData();
    form.append('kind', kind);
    form.append('file', file, file.name);
    const headers: Record<string, string> = { Accept: 'application/json', ...(this.token ? { Authorization: `Bearer ${this.token}` } : {}) };
    const response = await fetch(`${this.baseUrl}/contracts/${encodeURIComponent(contractId)}/documents`, { method: 'POST', headers, body: form });
    if (!response.ok) {
      let errorBody: { error?: { code?: string; message?: string; fields?: Record<string, string> } } = {};
      try { errorBody = await response.json(); } catch { /* non-JSON response */ }
      throw new ApiError(response.status, errorBody.error?.code || 'HTTP_ERROR', errorBody.error?.message || `Upload failed with status ${response.status}`, errorBody.error?.fields);
    }
    return ContractDocumentSchema.parse(await response.json());
  }
  async getContractDocumentFile(id: string): Promise<Blob> {
    const response = await fetch(`${this.baseUrl}/contract-documents/${encodeURIComponent(id)}/file`, { method: 'GET', headers: this.token ? { Authorization: `Bearer ${this.token}` } : {} });
    if (!response.ok) {
      let errorBody: { error?: { code?: string; message?: string } } = {};
      try { errorBody = await response.json(); } catch { /* non-JSON response */ }
      throw new ApiError(response.status, errorBody.error?.code || 'HTTP_ERROR', errorBody.error?.message || `Download failed with status ${response.status}`);
    }
    return response.blob();
  }

  async listClients(): Promise<Client[]> {
    return this.request('/clients', { method: 'GET' }, z.array(ClientSchema));
  }


  async listStockReservations(): Promise<StockReservation[]> {
    return this.request('/stock/reservations', { method: 'GET' }, z.array(StockReservationSchema));
  }

  async createStockReservation(input: StockReservationInput, idempotencyKey: string): Promise<StockReservation> {
    return this.request('/stock/reservations', { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input) }, StockReservationSchema);
  }

  async setStockReservationStatus(id: string, status: StockReservationStatus, note: string): Promise<StockReservation> {
    return this.request('/stock/reservations/' + encodeURIComponent(id) + '/status', { method: 'POST', body: JSON.stringify({ status, note }) }, StockReservationSchema);
  }

  async convertStockReservation(id: string, idempotencyKey: string): Promise<StockReservationConversionResult> {
    return this.request('/stock/reservations/' + encodeURIComponent(id) + '/convert', { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey } }, StockReservationConversionResultSchema);
  }

  async listStockSerials(): Promise<StockSerial[]> {
    return this.request('/stock/serials', { method: 'GET' }, z.array(StockSerialSchema));
  }

  async recordStockSerialEvent(id: string, input: StockSerialEventInput, idempotencyKey: string): Promise<StockSerial> {
    return this.request('/stock/serials/' + encodeURIComponent(id) + '/events', { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input) }, StockSerialSchema);
  }

  async listStockItems(): Promise<StockItem[]> {
    return this.request('/stock', { method: 'GET' }, z.array(StockItemSchema));
  }

  async adjustStock(itemId: string, input: StockAdjustmentInput): Promise<StockAdjustmentResult> {
    const { idempotencyKey, ...body } = input;
    return this.request(`/stock/items/${encodeURIComponent(itemId)}/adjustments`, {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(body),
    }, StockAdjustmentResultSchema);
  }

  async listStockAdjustments(): Promise<StockAdjustment[]> {
    return this.request('/stock/adjustments', { method: 'GET' }, z.array(StockAdjustmentSchema));
  }

  async listStockAllocations(): Promise<StockAllocation[]> {
    return this.request('/stock/allocations', { method: 'GET' }, z.array(StockAllocationSchema));
  }

  async reverseStockAllocation(allocationId: string, reason: string, idempotencyKey: string): Promise<StockAllocationReversalResult> {
    return this.request(`/stock/allocations/${encodeURIComponent(allocationId)}/reverse`, {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
      body: JSON.stringify({ reason }),
    }, StockAllocationReversalResultSchema);
  }

  async createStockIntake(input: StockIntakeInput): Promise<StockItem[]> {
    const { idempotencyKey, ...intake } = input;
    return this.request('/stock/intakes', {
      method: 'POST',
      headers: idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : {},
      body: JSON.stringify(intake),
    }, z.array(StockItemSchema));
  }

  async allocateStock(itemId: string, clientId: string, quantity: number, idempotencyKey?: string): Promise<StockAllocationResult> {
    return this.request(`/stock/items/${encodeURIComponent(itemId)}/assign`, {
      method: 'POST',
      headers: idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : {},
      body: JSON.stringify({ clientId, quantity }),
    }, StockAllocationResultSchema);
  }

  async listSuppliers(includeArchived = false): Promise<Supplier[]> {
    return this.request(`/stock/suppliers${includeArchived ? '?includeArchived=true' : ''}`, { method: 'GET' }, z.array(SupplierSchema));
  }

  async createSupplier(input: SupplierInput): Promise<Supplier> {
    return this.request('/stock/suppliers', { method: 'POST', body: JSON.stringify(input) }, SupplierSchema);
  }

  async updateSupplier(id: string, input: SupplierInput): Promise<Supplier> {
    return this.request(`/stock/suppliers/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(input) }, SupplierSchema);
  }

  async setSupplierArchived(id: string, archived: boolean): Promise<Supplier> {
    const action = archived ? 'archive' : 'restore';
    return this.request(`/stock/suppliers/${encodeURIComponent(id)}/${action}`, { method: 'POST' }, SupplierSchema);
  }

  async listCouriers(includeArchived = false): Promise<Courier[]> {
    return this.request(`/stock/couriers${includeArchived ? '?includeArchived=true' : ''}`, { method: 'GET' }, z.array(CourierSchema));
  }

  async createCourier(input: CourierInput): Promise<Courier> {
    return this.request('/stock/couriers', { method: 'POST', body: JSON.stringify(input) }, CourierSchema);
  }

  async updateCourier(id: string, input: CourierInput): Promise<Courier> {
    return this.request(`/stock/couriers/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(input) }, CourierSchema);
  }

  async setCourierArchived(id: string, archived: boolean): Promise<Courier> {
    const action = archived ? 'archive' : 'restore';
    return this.request(`/stock/couriers/${encodeURIComponent(id)}/${action}`, { method: 'POST' }, CourierSchema);
  }

  async createCourierService(courierId: string, input: CourierServiceInput): Promise<CourierService> {
    return this.request(`/stock/couriers/${encodeURIComponent(courierId)}/services`, { method: 'POST', body: JSON.stringify(input) }, CourierServiceSchema);
  }

  async updateCourierService(id: string, input: CourierServiceInput): Promise<CourierService> {
    return this.request(`/stock/courier-services/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(input) }, CourierServiceSchema);
  }

  async setCourierServiceArchived(id: string, archived: boolean): Promise<CourierService> {
    const action = archived ? 'archive' : 'restore';
    return this.request(`/stock/courier-services/${encodeURIComponent(id)}/${action}`, { method: 'POST' }, CourierServiceSchema);
  }


  async listPurchases(filters: { supplierId?: string; status?: PurchaseStatus; from?: ISODate; to?: ISODate } = {}): Promise<Purchase[]> {
    const params = new URLSearchParams();
    if (filters.supplierId) params.set('supplierId', filters.supplierId);
    if (filters.status) params.set('status', filters.status);
    if (filters.from) params.set('from', filters.from);
    if (filters.to) params.set('to', filters.to);
    const query = params.toString() ? '?' + params.toString() : '';
    return this.request('/stock/purchases' + query, { method: 'GET' }, z.array(PurchaseSchema));
  }

  async createPurchase(input: PurchaseInput, idempotencyKey: string): Promise<Purchase> {
    return this.request('/stock/purchases', {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
    }, PurchaseSchema);
  }

  async updatePurchase(id: string, input: PurchaseUpdateInput): Promise<Purchase> {
    return this.request('/stock/purchases/' + encodeURIComponent(id), { method: 'PUT', body: JSON.stringify(input) }, PurchaseSchema);
  }

  async setPurchaseStatus(id: string, status: 'ordered' | 'cancelled'): Promise<Purchase> {
    return this.request('/stock/purchases/' + encodeURIComponent(id) + '/status', { method: 'POST', body: JSON.stringify({ status }) }, PurchaseSchema);
  }

  async addPurchaseLine(id: string, input: PurchaseLineInput, idempotencyKey?: string): Promise<Purchase> {
    return this.request('/stock/purchases/' + encodeURIComponent(id) + '/lines', {
      method: 'POST', ...(idempotencyKey ? { headers: { 'Idempotency-Key': idempotencyKey } } : {}), body: JSON.stringify(input),
    }, PurchaseSchema);
  }

  async updatePurchaseLine(id: string, lineId: string, input: PurchaseLineInput): Promise<Purchase> {
    return this.request('/stock/purchases/' + encodeURIComponent(id) + '/lines/' + encodeURIComponent(lineId), { method: 'PUT', body: JSON.stringify(input) }, PurchaseSchema);
  }

  async deletePurchaseLine(id: string, lineId: string): Promise<Purchase> {
    return this.request('/stock/purchases/' + encodeURIComponent(id) + '/lines/' + encodeURIComponent(lineId), { method: 'DELETE' }, PurchaseSchema);
  }

  async listPurchaseReceipts(id: string): Promise<PurchaseReceipt[]> {
    return this.request('/stock/purchases/' + encodeURIComponent(id) + '/receipts', { method: 'GET' }, z.array(PurchaseReceiptSchema));
  }

  async receivePurchase(id: string, input: ReceivePurchaseInput, idempotencyKey: string): Promise<PurchaseReceiptResult> {
    return this.request('/stock/purchases/' + encodeURIComponent(id) + '/receive', {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
    }, PurchaseReceiptResultSchema);
  }

  async listPurchaseShipments(id: string): Promise<PurchaseShipment[]> {
    return this.request('/stock/purchases/' + encodeURIComponent(id) + '/shipments', { method: 'GET' }, z.array(PurchaseShipmentSchema));
  }

  async createPurchaseShipment(id: string, input: PurchaseShipmentInput, idempotencyKey: string): Promise<PurchaseShipment> {
    return this.request('/stock/purchases/' + encodeURIComponent(id) + '/shipments', {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
    }, PurchaseShipmentSchema);
  }

  async setPurchaseShipmentStatus(id: string, status: PurchaseShipmentStatus, note = ''): Promise<PurchaseShipment> {
    return this.request('/stock/shipments/' + encodeURIComponent(id) + '/status', {
      method: 'POST', body: JSON.stringify({ status, note }),
    }, PurchaseShipmentSchema);
  }

  async createPurchaseShipmentParcel(id: string, input: PurchaseShipmentParcelInput, idempotencyKey: string): Promise<PurchaseShipmentParcel> {
    return this.request('/stock/shipments/' + encodeURIComponent(id) + '/parcels', {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
    }, PurchaseShipmentParcelSchema);
  }

  async setPurchaseShipmentParcelStatus(id: string, parcelId: string, status: PurchaseShipmentStatus, note = ''): Promise<PurchaseShipmentParcel> {
    return this.request('/stock/shipments/' + encodeURIComponent(id) + '/parcels/' + encodeURIComponent(parcelId) + '/status', {
      method: 'POST', body: JSON.stringify({ status, note }),
    }, PurchaseShipmentParcelSchema);
  }


  async listSupplierInvoices(supplierId: string): Promise<SupplierInvoice[]> {
    return this.request('/stock/suppliers/' + encodeURIComponent(supplierId) + '/invoices', { method: 'GET' }, z.array(SupplierInvoiceSchema));
  }

  async listSupplierPaymentBatches(supplierId: string): Promise<SupplierPaymentBatch[]> {
    return this.request('/stock/suppliers/' + encodeURIComponent(supplierId) + '/payment-batches', { method: 'GET' }, z.array(SupplierPaymentBatchSchema));
  }

  async createSupplierPaymentBatch(supplierId: string, input: SupplierPaymentBatchInput, idempotencyKey: string): Promise<SupplierPaymentBatch> {
    return this.request('/stock/suppliers/' + encodeURIComponent(supplierId) + '/payment-batches', {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
    }, SupplierPaymentBatchSchema);
  }

  async listPurchaseSupplierInvoices(purchaseId: string): Promise<SupplierInvoice[]> {
    return this.request('/stock/purchases/' + encodeURIComponent(purchaseId) + '/supplier-invoices', { method: 'GET' }, z.array(SupplierInvoiceSchema));
  }

  async createSupplierInvoice(purchaseId: string, input: SupplierInvoiceInput, idempotencyKey: string): Promise<SupplierInvoice> {
    return this.request('/stock/purchases/' + encodeURIComponent(purchaseId) + '/supplier-invoices', {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
    }, SupplierInvoiceSchema);
  }

  async getSupplierInvoiceReconciliation(invoiceId: string): Promise<SupplierInvoiceReconciliation> {
    return this.request('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/reconciliation', { method: 'GET' }, SupplierInvoiceReconciliationSchema);
  }

  async reconcileSupplierInvoice(invoiceId: string, input: SupplierInvoiceReconciliationInput): Promise<SupplierInvoiceReconciliation> {
    return this.request('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/reconciliation', {
      method: 'POST', body: JSON.stringify(input),
    }, SupplierInvoiceReconciliationSchema);
  }

  async addSupplierPayment(invoiceId: string, input: SupplierPaymentInput, idempotencyKey: string): Promise<SupplierInvoice> {
    return this.request('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/payments', {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
    }, SupplierInvoiceSchema);
  }



  async createSupplierCreditNote(invoiceId: string, input: SupplierCreditNoteInput, idempotencyKey: string): Promise<SupplierInvoice> {
    return this.request('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/credit-notes', {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
    }, SupplierInvoiceSchema);
  }

  async listSupplierReturns(): Promise<SupplierReturn[]> {
    return this.request('/stock/returns', { method: 'GET' }, z.array(SupplierReturnSchema));
  }

  async createSupplierReturn(input: SupplierReturnInput, idempotencyKey: string): Promise<SupplierReturn> {
    return this.request('/stock/returns', { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input) }, SupplierReturnSchema);
  }

  async setSupplierReturnStatus(id: string, status: SupplierReturnStatus, note: string): Promise<SupplierReturn> {
    return this.request('/stock/returns/' + encodeURIComponent(id) + '/status', { method: 'POST', body: JSON.stringify({ status, note }) }, SupplierReturnSchema);
  }

  async linkSupplierReturnCreditNote(id: string, input: SupplierReturnCreditInput): Promise<SupplierReturn> {
    return this.request('/stock/returns/' + encodeURIComponent(id) + '/credit-note', { method: 'POST', body: JSON.stringify(input) }, SupplierReturnSchema);
  }

  async listSupplierReturnDispatches():Promise<SupplierReturnDispatch[]>{
    return this.request('/stock/return-dispatches',{method:'GET'},z.array(SupplierReturnDispatchSchema));
  }

  async createSupplierReturnDispatch(returnId:string,input:SupplierReturnDispatchInput,idempotencyKey:string):Promise<SupplierReturnDispatch>{
    return this.request('/stock/returns/'+encodeURIComponent(returnId)+'/dispatch',{method:'POST',headers:{'Idempotency-Key':idempotencyKey},body:JSON.stringify(input)},SupplierReturnDispatchSchema);
  }

  async setSupplierReturnDispatchStatus(id:string,status:SupplierReturnDispatchStatus,note:string):Promise<SupplierReturnDispatch>{
    return this.request('/stock/return-dispatches/'+encodeURIComponent(id)+'/status',{method:'POST',body:JSON.stringify({status,note})},SupplierReturnDispatchSchema);
  }

  async uploadSupplierReturnDispatchProof(id:string,proofType:SupplierReturnDispatchProofType,file:File):Promise<SupplierReturnDispatchProof>{
    return this.uploadFile('/stock/return-dispatches/'+encodeURIComponent(id)+'/proofs',file,SupplierReturnDispatchProofSchema,{proofType});
  }

  async downloadSupplierReturnDispatchProof(id:string):Promise<Blob>{
    return this.downloadFile('/stock/return-dispatch-proofs/'+encodeURIComponent(id)+'/download');
  }

  async reverseSupplierPayment(invoiceId: string, paymentId: string, input: SupplierPaymentReversalInput, idempotencyKey: string): Promise<SupplierInvoice> {
    return this.request('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/payments/' + encodeURIComponent(paymentId) + '/reversals', {
      method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input),
    }, SupplierInvoiceSchema);
  }

  async voidSupplierInvoice(invoiceId: string, reason: string): Promise<SupplierInvoice> {
    return this.request('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/void', {
      method: 'POST', body: JSON.stringify({ reason }),
    }, SupplierInvoiceSchema);
  }


  async listSupplierInvoiceDocuments(invoiceId: string): Promise<SupplierInvoiceDocument[]> {
    return this.request('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/documents', { method: 'GET' }, z.array(SupplierInvoiceDocumentSchema));
  }

  async uploadSupplierInvoiceDocument(invoiceId: string, file: File): Promise<SupplierInvoiceDocument> {
    return this.uploadFile('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/documents', file, SupplierInvoiceDocumentSchema);
  }

  async downloadSupplierInvoiceDocument(documentId: string): Promise<Blob> {
    return this.downloadFile('/stock/supplier-invoice-documents/' + encodeURIComponent(documentId) + '/file');
  }

  async listSupplierPaymentProofs(invoiceId: string, paymentId: string): Promise<SupplierPaymentProof[]> {
    return this.request('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/payments/' + encodeURIComponent(paymentId) + '/proofs', { method: 'GET' }, z.array(SupplierPaymentProofSchema));
  }

  async uploadSupplierPaymentProof(invoiceId: string, paymentId: string, file: File): Promise<SupplierPaymentProof> {
    return this.uploadFile('/stock/supplier-invoices/' + encodeURIComponent(invoiceId) + '/payments/' + encodeURIComponent(paymentId) + '/proofs', file, SupplierPaymentProofSchema);
  }

  async downloadSupplierPaymentProof(proofId: string): Promise<Blob> {
    return this.downloadFile('/stock/supplier-payment-proofs/' + encodeURIComponent(proofId) + '/file');
  }

  async listServices(includeInactive = false): Promise<CatalogueService[]> {
    return this.request(`/services${includeInactive ? '?includeInactive=true' : ''}`, { method: 'GET' }, z.array(CatalogueServiceSchema));
  }

  async listServiceCategories(): Promise<ServiceCategory[]> {
    return this.request('/services/categories', { method: 'GET' }, z.array(ServiceCategorySchema));
  }

  async listServiceUsage(): Promise<ServiceUsage[]> {
    return this.request('/services/usage', { method: 'GET' }, z.array(ServiceUsageSchema));
  }

  async createService(input: CreateCatalogueServiceInput): Promise<CatalogueService> {
    return this.request('/services', { method: 'POST', body: JSON.stringify(input) }, CatalogueServiceSchema);
  }

  async createServiceCategory(input: ServiceCategory): Promise<ServiceCategory> {
    return this.request('/services/categories', { method: 'POST', body: JSON.stringify(input) }, ServiceCategorySchema);
  }

  async updateServiceCategory(key: string, input: ServiceCategoryUpdateInput): Promise<ServiceCategory> {
    return this.request('/services/categories/' + encodeURIComponent(key), { method: 'PUT', body: JSON.stringify(input) }, ServiceCategorySchema);
  }

  async deleteServiceCategory(key: string): Promise<void> {
    await this.request('/services/categories/' + encodeURIComponent(key), { method: 'DELETE' });
  }
  async updateService(id: string, input: UpdateCatalogueServiceInput): Promise<CatalogueService> {
    return this.request(`/services/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(input) }, CatalogueServiceSchema);
  }

  async listServicePriceHistory(id: string): Promise<ServicePriceHistory[]> {
    return this.request(`/services/${encodeURIComponent(id)}/price-history`, { method: 'GET' }, z.array(ServicePriceHistorySchema));
  }

  async setServiceActive(id: string, active: boolean): Promise<CatalogueService> {
    const action = active ? 'restore' : 'archive';
    return this.request(`/services/${encodeURIComponent(id)}/${action}`, { method: 'POST' }, CatalogueServiceSchema);
  }

  async addServices(documentId: string, services: ServiceSelection[], idempotencyKey?: string): Promise<Doc> {
    return this.request('/documents/' + encodeURIComponent(documentId) + '/services', {
      method: 'POST',
      ...(idempotencyKey ? { headers: { 'Idempotency-Key': idempotencyKey } } : {}),
      body: JSON.stringify({ services }),
    }, DocSchema);
  }

  async listArchivedClients(): Promise<Client[]> {
    return this.request('/clients/archived', { method: 'GET' }, z.array(ClientSchema));
  }

  async findPotentialDuplicateClients(input: CreateClientInput): Promise<ClientDuplicateMatch[]> {
    const { idempotencyKey: _ignoredKey, ...client } = input;
    return this.request('/clients/check-duplicates', {
      method: 'POST',
      body: JSON.stringify(client),
    }, z.array(ClientDuplicateMatchSchema));
  }

  async createClient(input: CreateClientInput): Promise<Client> {
    const { idempotencyKey, ...client } = input;
    return this.request('/clients', {
      method: 'POST',
      headers: idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : {},
      body: JSON.stringify(client),
    }, ClientSchema);
  }

  async archiveClient(id: string): Promise<Client> {
    return this.request(`/clients/${id}`, { method: 'DELETE' }, ClientSchema);
  }

  async restoreClient(id: string): Promise<Client> {
    return this.request(`/clients/${id}/restore`, { method: 'POST' }, ClientSchema);
  }

  async updateClient(id: string, input: Partial<CreateClientInput>): Promise<Client> {
    const { idempotencyKey: _ignoredKey, ...changes } = input;
    return this.request(`/clients/${id}`, {
      method: 'PUT',
      body: JSON.stringify(changes),
    }, ClientSchema);
  }

  async listDocuments(filters?: DocumentFilters): Promise<Doc[]> {
    const params = new URLSearchParams();
    if (filters?.type) params.set('type', filters.type);
    if (filters?.status) params.set('status', filters.status);
    if (filters?.clientId) params.set('clientId', filters.clientId);
    if (filters?.q) params.set('q', filters.q);
    if (filters?.from) params.set('from', filters.from);
    if (filters?.to) params.set('to', filters.to);

    const query = params.toString() ? `?${params.toString()}` : '';
    return this.request(`/documents${query}`, { method: 'GET' }, z.array(DocSchema));
  }

  async listArchivedDocuments(): Promise<Doc[]> {
    return this.request('/documents/archived', { method: 'GET' }, z.array(DocSchema));
  }

  async getDocument(id: string): Promise<Doc> {
    return this.request(`/documents/${id}`, { method: 'GET' }, DocSchema);
  }

  async createDraft(input: CreateDraftInput): Promise<Doc> {
    const { idempotencyKey, ...draft } = input;
    return this.request('/documents', {
      method: 'POST',
      headers: idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : {},
      body: JSON.stringify(draft),
    }, DocSchema);
  }

  async updateDraft(id: string, input: Partial<CreateDraftInput>): Promise<Doc> {
    return this.request(`/documents/${id}`, {
      method: 'PUT',
      body: JSON.stringify(input),
    }, DocSchema);
  }

  async archiveDraft(id: string): Promise<Doc> {
    return this.request(`/documents/${id}/archive`, { method: 'POST' }, DocSchema);
  }

  async restoreDraft(id: string): Promise<Doc> {
    return this.request(`/documents/${id}/restore`, { method: 'POST' }, DocSchema);
  }

  async deleteDraft(id: string, confirm: boolean): Promise<Doc> {
    return this.request(`/documents/${id}`, {
      method: 'DELETE',
      body: JSON.stringify({ confirm }),
    }, DocSchema);
  }

  async createReplacementQuotation(id: string): Promise<Doc> {
    return this.request(`/quotations/${id}/replacement`, { method: 'POST' }, DocSchema);
  }

  async updateIssuedQuotation(
    id: string,
    input: Partial<CreateDraftInput>,
    confirm: boolean
  ): Promise<Doc> {
    const { idempotencyKey, ...revision } = input;
    return this.request(`/quotations/${id}/revision`, {
      method: 'PUT',
      headers: idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : {},
      body: JSON.stringify({ ...revision, confirm }),
    }, DocSchema);
  }

  async listQuotationRevisions(id: string): Promise<DocumentRevision[]> {
    return this.request(`/quotations/${id}/revisions`, { method: 'GET' }, z.array(DocumentRevisionSchema));
  }

  async issueDocument(id: string, issueDate?: ISODate): Promise<Doc> {
    return this.request(`/documents/${id}/issue`, {
      method: 'POST',
      body: issueDate ? JSON.stringify({ issueDate }) : undefined,
    }, DocSchema);
  }

  async addPayment(id: string, input: AddPaymentInput): Promise<Doc> {
    const { idempotencyKey, ...payment } = input;
    return this.request(`/documents/${id}/payments`, {
      method: 'POST',
      headers: idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : {},
      body: JSON.stringify(payment),
    }, DocSchema);
  }

  async reversePayment(id:string,paymentId:string,input:PaymentReversalInput,idempotencyKey:string):Promise<Doc>{
    return this.request(`/documents/${encodeURIComponent(id)}/payments/${encodeURIComponent(paymentId)}/reversals`,{method:'POST',headers:{'Idempotency-Key':idempotencyKey},body:JSON.stringify(input)},DocSchema);
  }

  async listPaymentProofs(paymentId: string): Promise<PaymentProof[]> {
    return this.request(`/payments/${encodeURIComponent(paymentId)}/proofs`, { method: 'GET' }, z.array(PaymentProofSchema));
  }

  async uploadPaymentProof(paymentId: string, file: File): Promise<PaymentProof> {
    const form = new FormData();
    form.append('file', file, file.name);
    const headers: Record<string, string> = { Accept: 'application/json', ...(this.token ? { Authorization: `Bearer ${this.token}` } : {}) };
    const response = await fetch(`${this.baseUrl}/payments/${encodeURIComponent(paymentId)}/proofs`, { method: 'POST', headers, body: form });
    if (!response.ok) {
      let errorBody: { error?: { code?: string; message?: string; fields?: Record<string, string> } } = {};
      try { errorBody = await response.json(); } catch { /* non-JSON response */ }
      throw new ApiError(response.status, errorBody.error?.code || 'HTTP_ERROR', errorBody.error?.message || `Proof upload failed with status ${response.status}`, errorBody.error?.fields);
    }
    return PaymentProofSchema.parse(await response.json());
  }

  async getPaymentProofFile(id: string): Promise<Blob> {
    const response = await fetch(`${this.baseUrl}/payment-proofs/${encodeURIComponent(id)}/file`, { method: 'GET', headers: this.token ? { Authorization: `Bearer ${this.token}` } : {} });
    if (!response.ok) {
      let errorBody: { error?: { code?: string; message?: string } } = {};
      try { errorBody = await response.json(); } catch { /* non-JSON response */ }
      throw new ApiError(response.status, errorBody.error?.code || 'HTTP_ERROR', errorBody.error?.message || `Proof download failed with status ${response.status}`);
    }
    return response.blob();
  }

  async updateStatus(id: string, status: string, reason?: string): Promise<Doc> {
    return this.request('/documents/' + id + '/status', { method: 'POST', body: JSON.stringify({ status, ...(reason === undefined ? {} : { reason }) }) }, DocSchema);
  }

  async setFollowUp(id: string, followUpDate: ISODate | null): Promise<Doc> {
    return this.request(`/documents/${id}/follow-up`, {
      method: 'POST',
      body: JSON.stringify({ followUpDate }),
    }, DocSchema);
  }

  async convertQuotation(id: string): Promise<Doc> {
    return this.request(`/quotations/${id}/convert`, {
      method: 'POST',
    }, DocSchema);
  }

  async exportDocument(id: string, format: 'docx' | 'pdf'): Promise<Blob> {
    const url = `${this.baseUrl}/documents/${id}/export?format=${format}`;
    const res = await fetch(url, { method: 'POST', headers: this.token ? { Authorization: `Bearer ${this.token}` } : {} });
    if (!res.ok) {
      let code = 'EXPORT_FAILED';
      let message = 'Export failed';
      try {
        const err = await res.json();
        code = err.error?.code || code;
        message = err.error?.message || message;
      } catch {
        // Non-JSON
      }
      throw new ApiError(res.status, code, message);
    }
    return res.blob();
  }

  async revealFolder(id: string): Promise<{ success: boolean; path: string }> {
    return this.request(`/documents/${id}/reveal`, { method: 'POST' });
  }

  async listActionApprovals(): Promise<ActionApproval[]> {
    return this.request('/approvals', { method: 'GET' });
  }

  async listApprovalHistory(limit = 50): Promise<ActionApproval[]> {
    return this.request(`/approvals/history?limit=${limit}`, { method: 'GET' });
  }

  async decideActionApproval(id: string, approve: boolean): Promise<ActionApproval> {
    return this.request(`/approvals/${encodeURIComponent(id)}/decision`, { method: 'POST', body: JSON.stringify({ approve }) });
  }
  async reconcileActionApproval(id: string, outcome: 'confirmed_executed' | 'confirmed_not_executed', explanation: string): Promise<ActionApproval> {
    return this.request(`/approvals/${encodeURIComponent(id)}/reconciliation`, { method: 'POST', body: JSON.stringify({ outcome, explanation }) });
  }

  async getDashboard(year?: number): Promise<DashboardSummary> {
    const query = year ? `?year=${year}` : '';
    return this.request(`/dashboard${query}`, { method: 'GET' }, DashboardSummarySchema);
  }

  async getSettings(): Promise<Settings> {
    return this.request('/settings', { method: 'GET' }, SettingsSchema);
  }

  async updateSettings(settings: Settings): Promise<Settings> {
    return this.request('/settings', {
      method: 'PUT',
      body: JSON.stringify(settings),
    }, SettingsSchema);
  }

  async getStorage(): Promise<Storage> {
    return this.request('/storage', { method: 'GET' }, StorageSchema);
  }

  async getBackupStatus(): Promise<BackupStatus> {
    return this.request('/backup/status', { method: 'GET' }, BackupStatusSchema);
  }

  async runBackup(): Promise<BackupStatus> {
    const result = await this.request<{ status: BackupStatus }>('/backup/run', { method: 'POST' });
    return result.status;
  }

  async exportFullBackup(): Promise<Blob> {
    const res = await fetch(this.baseUrl+"/backup/export", { method:"GET", headers:this.token ? { Authorization:"Bearer "+this.token } : {} });
    if (!res.ok) throw new ApiError(res.status,"EXPORT_FAILED","Full-profile export failed");
    return res.blob();
  }

  async importData(file: File, destination: string): Promise<DataImportResult> {
    return this.uploadFile("/data/import",file,DataImportResultSchema,{destination});
  }

  async activateImportedProfile(destination: string): Promise<void> {
    await this.request("/data/activate",{method:"POST",body:JSON.stringify({destination})});
  }

  async moveDataLocation(destination: string, kind: "data" | "clients" | "templates" = "data"): Promise<void> {
    await this.request("/data/move",{method:"POST",body:JSON.stringify({destination,kind})});
  }
  async pickStorageFolder(initial: string, kind: string): Promise<string> {
    const result = await this.request<{path: string}>("/storage/pick-folder", {method:"POST", body:JSON.stringify({initial,kind})});
    return result.path;
  }

  async getCapabilities(): Promise<Capabilities> {
    return this.request('/capabilities', { method: 'GET' }, CapabilitiesSchema);
  }

  async exportRegisterSpreadsheet(): Promise<Blob> {
    const url = `${this.baseUrl}/register/export.xlsx`;
    const res = await fetch(url, { method: 'GET', headers: this.token ? { Authorization: `Bearer ${this.token}` } : {} });
    if (!res.ok) {
      throw new ApiError(res.status, 'EXPORT_FAILED', 'Failed to export register spreadsheet');
    }
    return res.blob();
  }
}
