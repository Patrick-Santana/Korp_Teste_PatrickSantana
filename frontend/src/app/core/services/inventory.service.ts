// ============================================================
// src/app/core/services/inventory.service.ts
// ============================================================
//
// RxJS USAGE:
//   - Observable<T>         → all HTTP calls return Observables
//   - catchError            → maps HTTP errors to user-friendly messages
//   - tap                   → side-effects (loading state, logging)
//   - retry(2)              → auto-retry transient failures twice
//   - BehaviorSubject       → reactive product list cache
//   - map                   → transforms response shapes
//
// LIFECYCLE HOOKS USED:
//   - ngOnInit              → trigger initial data load
//   - ngOnDestroy           → unsubscribe to prevent memory leaks
//     (handled via takeUntilDestroyed() in Angular 17)

import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import {
  Observable, BehaviorSubject, throwError, EMPTY
} from 'rxjs';
import { catchError, tap, retry, map } from 'rxjs/operators';
import { environment } from '../../../environments/environment';
import { Product, CreateProductRequest, ApiError } from '../models';

@Injectable({ providedIn: 'root' })
export class InventoryService {
  private http = inject(HttpClient);
  private base = environment.inventoryApiUrl;

  // ── Reactive product cache (BehaviorSubject) ───────────────
  // Components subscribe to products$ and always receive the
  // latest list. No need to manually call "refresh".
  private _products$ = new BehaviorSubject<Product[]>([]);
  readonly products$ = this._products$.asObservable();

  // ── CRUD ───────────────────────────────────────────────────

  /**
   * Load all products and push into the BehaviorSubject.
   * Angular lifecycle: called in ngOnInit of ProductListComponent.
   */
  loadProducts(): Observable<Product[]> {
    return this.http.get<Product[]>(`${this.base}/products`).pipe(
      retry(2),
      tap(products => this._products$.next(products)),
      catchError(this.handleError)
    );
  }

  getProduct(id: string): Observable<Product> {
    return this.http.get<Product>(`${this.base}/products/${id}`).pipe(
      catchError(this.handleError)
    );
  }

  createProduct(req: CreateProductRequest): Observable<Product> {
    return this.http.post<Product>(`${this.base}/products`, req).pipe(
      tap(newProduct => {
        // Optimistically update the local cache without re-fetching
        const current = this._products$.getValue();
        this._products$.next([newProduct, ...current]);
      }),
      catchError(this.handleError)
    );
  }

  updateProduct(id: string, req: Partial<CreateProductRequest>): Observable<Product> {
    return this.http.put<Product>(`${this.base}/products/${id}`, req).pipe(
      tap(updated => {
        const current = this._products$.getValue();
        this._products$.next(
          current.map(p => p.id === id ? updated : p)
        );
      }),
      catchError(this.handleError)
    );
  }

  deleteProduct(id: string): Observable<void> {
    return this.http.delete<void>(`${this.base}/products/${id}`).pipe(
      tap(() => {
        const current = this._products$.getValue();
        this._products$.next(current.filter(p => p.id !== id));
      }),
      catchError(this.handleError)
    );
  }

  // ── Shared error handler ───────────────────────────────────

  private handleError(err: HttpErrorResponse): Observable<never> {
    let message = 'An unexpected error occurred';
    if (err.error?.error) {
      message = err.error.error;
    } else if (err.status === 0) {
      message = 'Inventory service is unreachable';
    } else if (err.status === 409) {
      message = err.error?.error ?? 'Conflict: product code already exists';
    } else if (err.status === 422) {
      message = err.error?.error ?? 'Insufficient balance';
    }
    return throwError(() => ({ message, status: err.status } as { message: string; status: number }));
  }
}
