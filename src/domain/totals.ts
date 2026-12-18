import { paidSum } from './payments.ts';
import type { Cents, LineItem, Payment } from '../api/types.ts';

export function calculateLineTotal(qty: number, unitPriceCents: Cents): Cents {
  return Math.round(qty * unitPriceCents);
}

export function percentOfCents(amountCents:number,basisPoints:number):number{
  if(amountCents<=0||basisPoints<=0)return 0;
  if(basisPoints>=10000)return amountCents;
  const whole=Math.floor(amountCents/10000);
  const remainder=amountCents%10000;
  return whole*basisPoints+Math.floor((remainder*basisPoints+5000)/10000);
}

export function calculateLineDiscountCents(qty:number,unitPriceCents:Cents,basisPoints=0):number{
  return percentOfCents(calculateLineTotal(qty,unitPriceCents),basisPoints);
}

export function calculateLineNetTotal(qty:number,unitPriceCents:Cents,basisPoints=0):number{
  const gross=calculateLineTotal(qty,unitPriceCents);
  return gross-calculateLineDiscountCents(qty,unitPriceCents,basisPoints);
}

export interface CalculatedTotals {
  subtotalCents:Cents;
  lineDiscountCents:Cents;
  documentDiscountCents:Cents;
  discountCents:Cents;
  taxableSubtotalCents:Cents;
  taxCents:Cents;
  totalCents:Cents;
  paidCents:Cents;
  balanceCents:Cents;
}

export function calculateTotals(
  lines:LineItem[],
  taxRate:number=0,
  payments:Payment[]=[],
  documentDiscountBasisPoints=0
):CalculatedTotals{
  const subtotalCents=lines.reduce((sum,line)=>sum+calculateLineTotal(line.qty,line.unitPriceCents),0);
  const lineDiscountCents=lines.reduce((sum,line)=>sum+calculateLineDiscountCents(line.qty,line.unitPriceCents,line.discountBasisPoints||0),0);
  const afterLineDiscount=subtotalCents-lineDiscountCents;
  const documentDiscountCents=percentOfCents(afterLineDiscount,documentDiscountBasisPoints);
  const taxableSubtotalCents=afterLineDiscount-documentDiscountCents;
  const discountCents=lineDiscountCents+documentDiscountCents;
  const taxCents=Math.round(taxableSubtotalCents*taxRate);
  const totalCents=taxableSubtotalCents+taxCents;
  const paidCents=paidSum(payments);
  const balanceCents=totalCents-paidCents;
  return {subtotalCents,lineDiscountCents,documentDiscountCents,discountCents,taxableSubtotalCents,taxCents,totalCents,paidCents,balanceCents};
}
