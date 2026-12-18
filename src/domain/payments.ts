import type { Payment } from '../api/types.ts';

export function paymentNetCents(payment:Pick<Payment,'amountCents'|'reversedCents'|'reversals'>):number{
  const reversed=payment.reversedCents??payment.reversals?.reduce((sum,reversal)=>sum+reversal.amountCents,0)??0;
  return Math.max(0,payment.amountCents-reversed);
}

export function paidSum(payments:readonly Payment[]|null|undefined):number{
  return (payments||[]).reduce((sum,payment)=>sum+paymentNetCents(payment),0);
}
