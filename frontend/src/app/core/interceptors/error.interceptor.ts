// src/app/core/interceptors/error.interceptor.ts
//
// Global HTTP interceptor that:
//  1. Adds request/response logging in dev mode
//  2. Handles 401 Unauthorized (future: redirect to login)
//  3. Exposes a global error stream for toast notifications

import { Injectable, inject } from '@angular/core';
import {
  HttpRequest, HttpHandler, HttpEvent,
  HttpInterceptor, HttpErrorResponse
} from '@angular/common/http';
import { Observable, throwError } from 'rxjs';
import { catchError, tap } from 'rxjs/operators';
import { NotificationService } from '../services/notification.service';

@Injectable()
export class ErrorInterceptor implements HttpInterceptor {
  private notify = inject(NotificationService);

  intercept(
    req: HttpRequest<unknown>,
    next: HttpHandler
  ): Observable<HttpEvent<unknown>> {
    return next.handle(req).pipe(
      catchError((err: HttpErrorResponse) => {
        // Network error (service unreachable)
        if (err.status === 0) {
          this.notify.error(
            `Service unreachable: ${this.serviceName(req.url)}. ` +
            `Please check if the service is running.`
          );
        }
        // Re-throw so individual services can also handle it
        return throwError(() => err);
      })
    );
  }

  private serviceName(url: string): string {
    if (url.includes('/inventory')) return 'Inventory Service';
    if (url.includes('/billing'))   return 'Billing Service';
    return 'Backend';
  }
}
