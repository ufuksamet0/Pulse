'use client';
import Link from 'next/link';
import ActionForm from '../_product/ActionForm';
export default function Page(){return <section><h1>Simulation setup</h1><p>Import historical events and create a reproducible research simulation. Amounts use integer minor currency units; this product runs simulated orders.</p>
<ActionForm title="Import event dataset" path="/datasets" fields={[{name:'name',label:'Dataset name'},{name:'csv',label:'CSV events (timestamps in Unix milliseconds)',type:'textarea',initial:'ts,symbol,price_ticks,qty_lots\n1767225600000,ACME,100,10\n1767225601000,ACME,101,5'}]}/>
<ActionForm title="Create simulation" path="/simulations" fields={[{name:'dataset_id',label:'Dataset',source:'/datasets',optional:true},{name:'seed',label:'Random seed',type:'number',initial:7},{name:'cash',label:'Starting cash in minor units',type:'number',initial:1000000},{name:'fee_bps',label:'Trading fee in basis points',type:'number',initial:0}]}/>
<p><Link href="/">Open terminal to place simulated orders →</Link></p></section>;}
