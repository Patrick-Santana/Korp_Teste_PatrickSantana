// src/app/features/invoices/invoice-form/invoice-form.component.ts
//
// LIFECYCLE:
//   ngOnInit → load available products for the selector
//
// RXJS:
//   combineLatest → wait for products and form changes simultaneously
//   distinctUntilChanged → avoid re-rendering on same value

import {
  Component, OnInit, inject, signal, computed
} from '@angular/core';
import { CommonModule } from '@angular/common';
import {
  ReactiveFormsModule, FormBuilder, FormArray,
  Validators, FormGroup
} from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

import { MatFormFieldModule }   from '@angular/material/form-field';
import { MatInputModule }       from '@angular/material/input';
import { MatButtonModule }      from '@angular/material/button';
import { MatIconModule }        from '@angular/material/icon';
import { MatSelectModule }      from '@angular/material/select';
import { MatCardModule }        from '@angular/material/card';
import { MatDividerModule }     from '@angular/material/divider';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatTooltipModule }     from '@angular/material/tooltip';

import { BillingService }      from '../../../core/services/billing.service';
import { InventoryService }    from '../../../core/services/inventory.service';
import { NotificationService } from '../../../core/services/notification.service';
import { Product }             from '../../../core/models';

@Component({
  selector: 'app-invoice-form',
  standalone: true,
  imports: [
    CommonModule, ReactiveFormsModule, RouterModule,
    MatFormFieldModule, MatInputModule, MatButtonModule,
    MatIconModule, MatSelectModule, MatCardModule,
    MatDividerModule, MatProgressSpinnerModule, MatTooltipModule,
  ],
  template: `
<div class="page-container">
  <div class="page-header">
    <button mat-icon-button routerLink="/invoices">
      <mat-icon>arrow_back</mat-icon>
    </button>
    <h1 class="page-title">New Invoice</h1>
  </div>

  <mat-card class="form-card">
    <form [formGroup]="form">

      <!-- Invoice header info -->
      <div class="info-banner">
        <mat-icon>info</mat-icon>
        <span>
          The invoice number will be assigned automatically.
          Status will start as <strong>Open</strong>.
        </span>
      </div>

      <mat-divider class="divider"></mat-divider>

      <!-- Items -->
      <h3 class="section-title">
        <mat-icon>shopping_cart</mat-icon>
        Products
      </h3>

      <div formArrayName="items">
        @for (item of itemsArray.controls; track $index; let i = $index) {
          <div [formGroupName]="i" class="item-row">

            <mat-form-field appearance="outline" class="product-field">
              <mat-label>Product</mat-label>
              <mat-select formControlName="product_id"
                          (selectionChange)="onProductSelected($event.value, i)">
                @for (p of products(); track p.id) {
                  <mat-option [value]="p.id" [disabled]="p.balance === 0">
                    <span class="product-option">
                      <code>{{ p.code }}</code>
                      {{ p.description }}
                      <span class="balance-hint"
                            [class.balance-zero]="p.balance === 0">
                        ({{ p.balance }} in stock)
                      </span>
                    </span>
                  </mat-option>
                }
              </mat-select>
              @if (item.get('product_id')?.hasError('required')) {
                <mat-error>Select a product</mat-error>
              }
            </mat-form-field>

            <mat-form-field appearance="outline" class="qty-field">
              <mat-label>Qty</mat-label>
              <input matInput type="number" formControlName="quantity" min="1"
                     [max]="getMaxQty(i)">
              @if (item.get('quantity')?.hasError('min')) {
                <mat-error>Min 1</mat-error>
              }
              @if (item.get('quantity')?.hasError('max')) {
                <mat-error>Exceeds stock</mat-error>
              }
            </mat-form-field>

            <button mat-icon-button color="warn"
                    type="button"
                    (click)="removeItem(i)"
                    matTooltip="Remove item"
                    [disabled]="itemsArray.length === 1">
              <mat-icon>remove_circle_outline</mat-icon>
            </button>
          </div>
        }
      </div>

      <button mat-stroked-button type="button" (click)="addItem()" class="add-item-btn">
        <mat-icon>add</mat-icon>
        Add Product
      </button>

      <mat-divider class="divider"></mat-divider>

      <div class="form-actions">
        <button mat-button type="button" routerLink="/invoices">Cancel</button>
        <button mat-raised-button color="primary" type="button"
                (click)="submit()"
                [disabled]="saving || form.invalid || itemsArray.length === 0">
          @if (saving) {
            <mat-spinner diameter="18" class="btn-spinner"></mat-spinner>
          }
          <mat-icon>save</mat-icon>
          Create Invoice
        </button>
      </div>
    </form>
  </mat-card>
</div>
  `,
  styles: [`
    .page-container { padding: 24px; max-width: 800px; margin: 0 auto; }
    .page-header { display: flex; align-items: center; gap: 12px; margin-bottom: 24px; }
    .page-title { font-size: 1.6rem; font-weight: 600; margin: 0; }
    .form-card { padding: 24px; }
    .info-banner { display: flex; align-items: center; gap: 10px; background: #e3f2fd; padding: 12px 16px; border-radius: 8px; color: #1565c0; margin-bottom: 16px; }
    .section-title { display: flex; align-items: center; gap: 8px; color: #3f51b5; font-size: 1.1rem; }
    .item-row { display: flex; gap: 12px; align-items: flex-start; margin-bottom: 8px; }
    .product-field { flex: 1; }
    .qty-field { width: 100px; }
    .product-option { display: flex; gap: 8px; align-items: center; }
    .balance-hint { font-size: 0.8rem; color: #666; }
    .balance-zero { color: #f44336 !important; }
    .add-item-btn { margin-top: 8px; }
    .divider { margin: 16px 0; }
    .form-actions { display: flex; justify-content: flex-end; gap: 12px; }
    .btn-spinner { display: inline-block; margin-right: 6px; vertical-align: middle; }
  `]
})
export class InvoiceFormComponent implements OnInit {
  private fb        = inject(FormBuilder);
  private billing   = inject(BillingService);
  private inventory = inject(InventoryService);
  private notify    = inject(NotificationService);
  private router    = inject(Router);

  products = signal<Product[]>([]);
  saving   = false;

  // Track max qty per row (from selected product's balance)
  private maxQtyMap = new Map<number, number>();

  form = this.fb.group({
    items: this.fb.array([])
  });

  get itemsArray(): FormArray { return this.form.get('items') as FormArray; }

  constructor() {
    this.inventory.products$
      .pipe(takeUntilDestroyed())
      .subscribe(p => this.products.set(p));
  }

  ngOnInit(): void {
    // Load products when the form initialises
    this.inventory.loadProducts().subscribe({
      error: (err) => this.notify.error(err.message ?? 'Failed to load products')
    });
    this.addItem(); // Start with one item row
  }

  addItem(): void {
    this.itemsArray.push(this.fb.group({
      product_id:   ['', Validators.required],
      product_code: [''],
      product_name: [''],
      quantity:     [1, [Validators.required, Validators.min(1)]]
    }));
  }

  removeItem(i: number): void {
    this.itemsArray.removeAt(i);
    this.maxQtyMap.delete(i);
  }

  onProductSelected(productId: string, rowIndex: number): void {
    const product = this.products().find(p => p.id === productId);
    if (!product) return;

    this.maxQtyMap.set(rowIndex, product.balance);

    const group = this.itemsArray.at(rowIndex) as FormGroup;
    group.patchValue({
      product_code: product.code,
      product_name: product.description,
    });

    // Update quantity validators with max = product balance
    group.get('quantity')!.setValidators([
      Validators.required, Validators.min(1), Validators.max(product.balance)
    ]);
    group.get('quantity')!.updateValueAndValidity();
  }

  getMaxQty(rowIndex: number): number {
    return this.maxQtyMap.get(rowIndex) ?? 9999;
  }

  submit(): void {
    if (this.form.invalid) return;
    this.saving = true;

    const items = this.itemsArray.value.map((item: any) => ({
      product_id:   item.product_id,
      product_code: item.product_code,
      product_name: item.product_name,
      quantity:     Number(item.quantity),
    }));

    this.billing.createInvoice({ items }).subscribe({
      next: (invoice) => {
        this.saving = false;
        this.notify.success(`Invoice #${invoice.number} created successfully`);
        this.router.navigate(['/invoices']);
      },
      error: (err) => {
        this.saving = false;
        this.notify.error(err.message ?? 'Failed to create invoice');
      }
    });
  }
}
