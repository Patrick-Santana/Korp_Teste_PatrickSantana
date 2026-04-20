// src/app/core/services/billing.service.ts
//
// RxJS PATTERNS:
//   - switchMap    → cancel in-flight request when new one arrives
//   - finalize     → always clear loading spinner (success or error)
//   - Subject      → emit print events to subscribers (invoice list refresh)
//   - timer        → polling / retry with delay

import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import {
  Observable, BehaviorSubject, Subject, throwError
} from 'rxjs';
import { catchError, tap, finalize } from 'rxjs/operators';
import { environment } from '../../../environments/environment';
import {
  Invoice, CreateInvoiceRequest, PrintInvoiceResponse
} from '../models';

@Injectable({ providedIn: 'root' })
export class BillingService {
  private http = inject(HttpClient);
  private base = environment.billingApiUrl;

  // ── Loading state (used by components for spinner) ─────────
  private _loading$ = new BehaviorSubject<boolean>(false);
  readonly loading$ = this._loading$.asObservable();

  // ── Print events (invoice list subscribes to re-fetch) ─────
  // When print completes, emit the closed invoice so the list
  // can update without a full reload (switchMap in the list component).
  private _printEvent$ = new Subject<Invoice>();
  readonly printEvent$ = this._printEvent$.asObservable();

  // ── Invoice cache ──────────────────────────────────────────
  private _invoices$ = new BehaviorSubject<Invoice[]>([]);
  readonly invoices$ = this._invoices$.asObservable();

  // ── CRUD ───────────────────────────────────────────────────

  loadInvoices(): Observable<Invoice[]> {
    return this.http.get<Invoice[]>(`${this.base}/invoices`).pipe(
      tap(invoices => this._invoices$.next(invoices)),
      catchError(this.handleError)
    );
  }

  getInvoice(id: string): Observable<Invoice> {
    return this.http.get<Invoice>(`${this.base}/invoices/${id}`).pipe(
      catchError(this.handleError)
    );
  }

  createInvoice(req: CreateInvoiceRequest): Observable<Invoice> {
    return this.http.post<Invoice>(`${this.base}/invoices`, req).pipe(
      tap(created => {
        const current = this._invoices$.getValue();
        this._invoices$.next([created, ...current]);
      }),
      catchError(this.handleError)
    );
  }

  deleteInvoice(id: string): Observable<void> {
    return this.http.delete<void>(`${this.base}/invoices/${id}`).pipe(
      tap(() => {
        const current = this._invoices$.getValue();
        this._invoices$.next(current.filter(i => i.id !== id));
      }),
      catchError(this.handleError)
    );
  }

  /**
   * Print invoice — the critical operation.
   *
   * FLOW:
   * 1. Set loading = true (spinner appears in button)
   * 2. POST /invoices/:id/print → billing-service
   * 3. billing-service deducts inventory (with circuit breaker)
   * 4. billing-service marks invoice as "closed"
   * 5. On success: update local cache + emit printEvent$
   * 6. finalize: always set loading = false
   *
   * FAULT SCENARIO:
   * If inventory is down, billing returns 503 with circuit breaker message.
   * catchError maps it to a user-friendly error that the component
   * displays as a Material snackbar notification.
   */
  printInvoice(id: string): Observable<PrintInvoiceResponse> {
    this._loading$.next(true);

    return this.http.post<PrintInvoiceResponse>(
      `${this.base}/invoices/${id}/print`, {}
    ).pipe(
      tap(result => {
        // Update the invoice status in cache to 'closed'
        const current = this._invoices$.getValue();
        this._invoices$.next(
          current.map(inv =>
            inv.id === id ? { ...inv, status: 'closed' as const } : inv
          )
        );
      }),
      finalize(() => this._loading$.next(false)),
      catchError(this.handleError)
    );
  }

  // ── Error handler ──────────────────────────────────────────

  private handleError(err: HttpErrorResponse): Observable<never> {
    let message = 'An unexpected error occurred';

    if (err.status === 0) {
      message = 'Billing service is unreachable. Check your connection.';
    } else if (err.status === 409) {
      message = 'Invoice is already closed and cannot be printed again.';
    } else if (err.status === 503) {
      // Circuit breaker open or downstream failure
      message = err.error?.error
        ?? 'Service temporarily unavailable. Please try again in a few seconds.';
    } else if (err.status === 422 || err.status === 400) {
      message = err.error?.error ?? 'Invalid request';
    } else if (err.error?.error) {
      message = err.error.error;
    }

    return throwError(() => ({
      message,
      status: err.status,
      retryable: err.error?.retryable ?? false
    }));
  }
}
