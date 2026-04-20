// src/app/core/models/index.ts

export interface Product {
  id: string;
  code: string;
  description: string;
  balance: number;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface CreateProductRequest {
  code: string;
  description: string;
  balance: number;
}

export type InvoiceStatus = 'open' | 'closed';

export interface InvoiceItem {
  id: string;
  invoice_id: string;
  product_id: string;
  product_code: string;
  product_name: string;
  quantity: number;
}

export interface Invoice {
  id: string;
  number: number;
  status: InvoiceStatus;
  total_items: number;
  created_at: string;
  updated_at: string;
  items?: InvoiceItem[];
}

export interface CreateInvoiceItem {
  product_id: string;
  product_code: string;
  product_name: string;
  quantity: number;
}

export interface CreateInvoiceRequest {
  items: CreateInvoiceItem[];
}

export interface PrintInvoiceResponse {
  invoice_id: string;
  invoice_number: number;
  status: InvoiceStatus;
  message: string;
}

export interface ApiError {
  error: string;
  retryable?: boolean;
}
