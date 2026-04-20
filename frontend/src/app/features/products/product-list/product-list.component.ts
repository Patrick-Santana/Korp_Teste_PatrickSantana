// src/app/features/products/product-list/product-list.component.ts
//
// ANGULAR LIFECYCLE HOOKS:
//   ngOnInit  → load products on component initialisation
//
// RXJS:
//   BehaviorSubject (in service) → products stream
//   takeUntilDestroyed()         → auto-unsubscribe on destroy (Angular 17)
//   AsyncPipe                    → handles subscribe/unsubscribe in template

import { Component, OnInit, inject, signal, DestroyRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

import { MatTableModule }       from '@angular/material/table';
import { MatButtonModule }      from '@angular/material/button';
import { MatIconModule }        from '@angular/material/icon';
import { MatChipsModule }       from '@angular/material/chips';
import { MatCardModule }        from '@angular/material/card';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatTooltipModule }     from '@angular/material/tooltip';
import { MatDialogModule, MatDialog } from '@angular/material/dialog';

import { InventoryService }    from '../../../core/services/inventory.service';
import { NotificationService } from '../../../core/services/notification.service';
import { Product }             from '../../../core/models';
import { ProductFormComponent } from '../product-form/product-form.component';

@Component({
  selector: 'app-product-list',
  standalone: true,
  imports: [
    CommonModule, RouterModule,
    MatTableModule, MatButtonModule, MatIconModule,
    MatChipsModule, MatCardModule, MatProgressBarModule,
    MatTooltipModule, MatDialogModule,
  ],
  template: `
<div class="page-container">
  <div class="page-header">
    <div>
      <h1 class="page-title">
        <mat-icon class="title-icon">inventory_2</mat-icon>
        Products
      </h1>
      <p class="page-subtitle">Manage your product inventory</p>
    </div>
    <button mat-raised-button color="primary" (click)="openForm()">
      <mat-icon>add</mat-icon>
      New Product
    </button>
  </div>

  @if (loading()) {
    <mat-progress-bar mode="indeterminate" class="loading-bar"></mat-progress-bar>
  }

  <mat-card class="table-card">
    <table mat-table [dataSource]="products()" class="full-width">

      <ng-container matColumnDef="code">
        <th mat-header-cell *matHeaderCellDef>Code</th>
        <td mat-cell *matCellDef="let p">
          <code class="code-chip">{{ p.code }}</code>
        </td>
      </ng-container>

      <ng-container matColumnDef="description">
        <th mat-header-cell *matHeaderCellDef>Description</th>
        <td mat-cell *matCellDef="let p">{{ p.description }}</td>
      </ng-container>

      <ng-container matColumnDef="balance">
        <th mat-header-cell *matHeaderCellDef>Balance</th>
        <td mat-cell *matCellDef="let p">
          <span [class.balance-low]="p.balance < 5"
                [class.balance-ok]="p.balance >= 5"
                class="balance-badge">
            {{ p.balance }}
          </span>
        </td>
      </ng-container>

      <ng-container matColumnDef="actions">
        <th mat-header-cell *matHeaderCellDef>Actions</th>
        <td mat-cell *matCellDef="let p">
          <button mat-icon-button color="primary"
                  (click)="openForm(p)"
                  matTooltip="Edit product">
            <mat-icon>edit</mat-icon>
          </button>
          <button mat-icon-button color="warn"
                  (click)="deleteProduct(p)"
                  matTooltip="Delete product">
            <mat-icon>delete</mat-icon>
          </button>
        </td>
      </ng-container>

      <tr mat-header-row *matHeaderRowDef="columns"></tr>
      <tr mat-row *matRowDef="let row; columns: columns;" class="table-row"></tr>

      <tr class="mat-row" *matNoDataRow>
        <td class="mat-cell empty-state" [attr.colspan]="columns.length">
          <mat-icon>inventory_2</mat-icon>
          <p>No products yet. Create your first product!</p>
        </td>
      </tr>
    </table>
  </mat-card>
</div>
  `,
  styles: [`
    .page-container { padding: 24px; max-width: 1100px; margin: 0 auto; }
    .page-header { display: flex; justify-content: space-between; align-items: flex-start; margin-bottom: 24px; }
    .page-title { display: flex; align-items: center; gap: 10px; font-size: 1.8rem; margin: 0; font-weight: 600; }
    .title-icon { font-size: 2rem; width: 2rem; height: 2rem; color: #3f51b5; }
    .page-subtitle { color: #666; margin: 4px 0 0 0; }
    .loading-bar { margin-bottom: 16px; }
    .table-card { overflow: hidden; }
    .full-width { width: 100%; }
    .table-row:hover { background: #f5f5f5; }
    .code-chip { background: #e8eaf6; color: #3f51b5; padding: 2px 8px; border-radius: 4px; font-family: monospace; }
    .balance-badge { padding: 4px 10px; border-radius: 12px; font-weight: 600; font-size: 0.85rem; }
    .balance-ok  { background: #e8f5e9; color: #2e7d32; }
    .balance-low { background: #fff3e0; color: #e65100; }
    .empty-state { text-align: center; padding: 48px; color: #999; }
    .empty-state mat-icon { font-size: 48px; width: 48px; height: 48px; }
  `]
})
export class ProductListComponent implements OnInit {
  private inventory  = inject(InventoryService);
  private notify     = inject(NotificationService);
  private dialog     = inject(MatDialog);
  private destroyRef = inject(DestroyRef);

  products = signal<Product[]>([]);
  loading  = signal(false);
  columns  = ['code', 'description', 'balance', 'actions'];

  constructor() {
    // Subscribe to reactive product cache; auto-cleans up on destroy
    this.inventory.products$
      .pipe(takeUntilDestroyed())
      .subscribe(p => this.products.set(p));
  }

  // Angular lifecycle: ngOnInit triggers the initial HTTP call
  ngOnInit(): void {
    this.loading.set(true);
    this.inventory.loadProducts()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => this.loading.set(false),
        error: (err: { message: string }) => {
          this.loading.set(false);
          this.notify.error(err.message ?? 'Failed to load products');
        }
      });
  }

  openForm(product?: Product): void {
    const ref = this.dialog.open(ProductFormComponent, {
      width: '480px',
      data: product ?? null,
    });
    ref.afterClosed().subscribe(saved => {
      if (saved) {
        this.loading.set(true);
        this.inventory.loadProducts()
          .pipe(takeUntilDestroyed(this.destroyRef))
          .subscribe({ next: () => this.loading.set(false), error: () => this.loading.set(false) });
      }
    });
  }

  deleteProduct(product: Product): void {
    if (!confirm(`Delete "${product.description}"?`)) return;
    this.inventory.deleteProduct(product.id).subscribe({
      next: () => this.notify.success('Product deleted'),
      error: (err: { message: string }) => this.notify.error(err.message ?? 'Delete failed'),
    });
  }
}
