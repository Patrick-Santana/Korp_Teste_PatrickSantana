// src/app/features/invoices/invoice-list/invoice-list.component.ts
//
// RXJS PATTERNS:
//   - combineLatest   → merge loading$ and invoices$ for template
//   - switchMap       → trigger print then refresh list
//   - finalize        → clear per-row loading state
//   - takeUntilDestroyed → prevent memory leaks

import {
  Component, OnInit, inject, signal
} from '@angular/core';
import { CommonModule, DatePipe } from '@angular/common';
import { Router, RouterModule } from '@angular/router';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';

import { MatTableModule }       from '@angular/material/table';
import { MatButtonModule }      from '@angular/material/button';
import { MatIconModule }        from '@angular/material/icon';
import { MatChipsModule }       from '@angular/material/chips';
import { MatCardModule }        from '@angular/material/card';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatTooltipModule }     from '@angular/material/tooltip';
import { MatBadgeModule }       from '@angular/material/badge';

import { BillingService }      from '../../../core/services/billing.service';
import { NotificationService } from '../../../core/services/notification.service';
import { Invoice }             from '../../../core/models';

@Component({
  selector: 'app-invoice-list',
  standalone: true,
  imports: [
    CommonModule, RouterModule, DatePipe,
    MatTableModule, MatButtonModule, MatIconModule,
    MatChipsModule, MatCardModule, MatProgressBarModule,
    MatProgressSpinnerModule, MatTooltipModule, MatBadgeModule,
  ],
  template: `
<div class="page-container">
  <div class="page-header">
    <div>
      <h1 class="page-title">
        <mat-icon class="title-icon">receipt_long</mat-icon>
        Invoices
      </h1>
      <p class="page-subtitle">Manage and print invoices</p>
    </div>
    <button mat-raised-button color="primary" [routerLink]="['/invoices/new']">
      <mat-icon>add</mat-icon>
      New Invoice
    </button>
  </div>

  @if (loading()) {
    <mat-progress-bar mode="indeterminate" class="loading-bar"></mat-progress-bar>
  }

  <mat-card class="table-card">
    <table mat-table [dataSource]="invoices()" class="full-width">

      <ng-container matColumnDef="number">
        <th mat-header-cell *matHeaderCellDef>#</th>
        <td mat-cell *matCellDef="let inv">
          <span class="invoice-number">{{ inv.number }}</span>
        </td>
      </ng-container>

      <ng-container matColumnDef="status">
        <th mat-header-cell *matHeaderCellDef>Status</th>
        <td mat-cell *matCellDef="let inv">
          <mat-chip
            [class.chip-open]="inv.status === 'open'"
            [class.chip-closed]="inv.status === 'closed'"
            [disabled]="true">
            <mat-icon matChipAvatar>
              {{ inv.status === 'open' ? 'lock_open' : 'lock' }}
            </mat-icon>
            {{ inv.status | titlecase }}
          </mat-chip>
        </td>
      </ng-container>

      <ng-container matColumnDef="items">
        <th mat-header-cell *matHeaderCellDef>Items</th>
        <td mat-cell *matCellDef="let inv">
          <span class="item-count">{{ inv.total_items }}</span> products
        </td>
      </ng-container>

      <ng-container matColumnDef="created_at">
        <th mat-header-cell *matHeaderCellDef>Created</th>
        <td mat-cell *matCellDef="let inv">
          {{ inv.created_at | date:'dd/MM/yyyy HH:mm' }}
        </td>
      </ng-container>

      <ng-container matColumnDef="actions">
        <th mat-header-cell *matHeaderCellDef>Actions</th>
        <td mat-cell *matCellDef="let inv">
          <button mat-icon-button [routerLink]="['/invoices', inv.id]"
                  matTooltip="View details">
            <mat-icon>visibility</mat-icon>
          </button>

          <!--
            PRINT BUTTON:
            - Shows spinner while printing (printing set in printingId signal)
            - Disabled when status is not 'open' or another print is in progress
            - On click: triggers print workflow via billing-service
          -->
          <button mat-raised-button color="accent"
                  class="print-btn"
                  [disabled]="inv.status !== 'open' || printingId() === inv.id"
                  (click)="printInvoice(inv)"
                  [matTooltip]="inv.status !== 'open' ? 'Already closed' : 'Print invoice'">
            @if (printingId() === inv.id) {
              <mat-spinner diameter="18" class="btn-spinner"></mat-spinner>
              Processing...
            } @else {
              <mat-icon>print</mat-icon>
              Print
            }
          </button>

          <button mat-icon-button color="warn"
                  (click)="deleteInvoice(inv)"
                  [disabled]="inv.status === 'closed'"
                  matTooltip="Delete invoice">
            <mat-icon>delete</mat-icon>
          </button>
        </td>
      </ng-container>

      <tr mat-header-row *matHeaderRowDef="columns"></tr>
      <tr mat-row *matRowDef="let row; columns: columns;" class="table-row"></tr>

      <tr class="mat-row" *matNoDataRow>
        <td class="mat-cell empty-state" [attr.colspan]="columns.length">
          <mat-icon>receipt_long</mat-icon>
          <p>No invoices yet. Create your first invoice!</p>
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
    .invoice-number { font-weight: 700; font-size: 1rem; color: #3f51b5; }
    .item-count { font-weight: 600; }
    .print-btn { min-width: 100px; }
    .btn-spinner { display: inline-block; margin-right: 6px; vertical-align: middle; }
    .chip-open  { background: #e8f5e9 !important; color: #2e7d32 !important; }
    .chip-closed { background: #f3e5f5 !important; color: #6a1b9a !important; }
    .empty-state { text-align: center; padding: 48px; color: #999; }
    .empty-state mat-icon { font-size: 48px; width: 48px; height: 48px; }
  `]
})
export class InvoiceListComponent implements OnInit {
  private billing = inject(BillingService);
  private notify  = inject(NotificationService);

  invoices   = signal<Invoice[]>([]);
  loading    = signal(false);
  printingId = signal<string | null>(null);  // tracks which invoice is being printed
  columns    = ['number', 'status', 'items', 'created_at', 'actions'];

  constructor() {
    this.billing.invoices$
      .pipe(takeUntilDestroyed())
      .subscribe(inv => this.invoices.set(inv));
  }

  ngOnInit(): void {
    this.loading.set(true);
    this.billing.loadInvoices().subscribe({
      next: () => this.loading.set(false),
      error: (err) => {
        this.loading.set(false);
        this.notify.error(err.message ?? 'Failed to load invoices');
      }
    });
  }

  printInvoice(invoice: Invoice): void {
    this.printingId.set(invoice.id);

    this.billing.printInvoice(invoice.id).subscribe({
      next: (result) => {
        this.printingId.set(null);
        this.notify.success(
          `Invoice #${result.invoice_number} printed and closed successfully!`
        );
      },
      error: (err) => {
        this.printingId.set(null);
        this.notify.error(
          err.message ?? 'Failed to print invoice. Please try again.'
        );
      }
    });
  }

  deleteInvoice(invoice: Invoice): void {
    if (!confirm(`Delete invoice #${invoice.number}?`)) return;

    this.billing.deleteInvoice(invoice.id).subscribe({
      next: () => this.notify.success(`Invoice #${invoice.number} deleted`),
      error: (err) => this.notify.error(err.message ?? 'Failed to delete'),
    });
  }
}
