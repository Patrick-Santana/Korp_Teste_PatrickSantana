// src/app/app.routes.ts
import { Routes } from '@angular/router';

export const routes: Routes = [
  { path: '', redirectTo: '/products', pathMatch: 'full' },

  {
    path: 'products',
    loadComponent: () =>
      import('./features/products/product-list/product-list.component')
        .then(m => m.ProductListComponent),
    title: 'Products — Invoice System'
  },

  {
    path: 'invoices',
    loadComponent: () =>
      import('./features/invoices/invoice-list/invoice-list.component')
        .then(m => m.InvoiceListComponent),
    title: 'Invoices — Invoice System'
  },

  {
    path: 'invoices/new',
    loadComponent: () =>
      import('./features/invoices/invoice-form/invoice-form.component')
        .then(m => m.InvoiceFormComponent),
    title: 'New Invoice — Invoice System'
  },

  { path: '**', redirectTo: '/products' }
];
