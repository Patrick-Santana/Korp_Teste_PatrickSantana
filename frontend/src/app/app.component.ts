// src/app/app.component.ts
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule, RouterOutlet } from '@angular/router';
import { MatToolbarModule } from '@angular/material/toolbar';
import { MatButtonModule }  from '@angular/material/button';
import { MatIconModule }    from '@angular/material/icon';
import { MatSidenavModule } from '@angular/material/sidenav';
import { MatListModule }    from '@angular/material/list';

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [
    CommonModule, RouterModule, RouterOutlet,
    MatToolbarModule, MatButtonModule, MatIconModule,
    MatSidenavModule, MatListModule,
  ],
  template: `
<mat-sidenav-container class="app-container">
  <mat-sidenav mode="side" opened class="sidenav">
    <div class="sidenav-header">
      <mat-icon class="logo-icon">receipt_long</mat-icon>
      <span class="logo-text">InvoiceSystem</span>
    </div>

    <mat-nav-list>
      <a mat-list-item routerLink="/products" routerLinkActive="active-link">
        <mat-icon matListItemIcon>inventory_2</mat-icon>
        <span matListItemTitle>Products</span>
      </a>
      <a mat-list-item routerLink="/invoices" routerLinkActive="active-link">
        <mat-icon matListItemIcon>receipt_long</mat-icon>
        <span matListItemTitle>Invoices</span>
      </a>
    </mat-nav-list>
  </mat-sidenav>

  <mat-sidenav-content class="main-content">
    <mat-toolbar color="primary" class="toolbar">
      <span class="toolbar-title">Invoice Issuance System</span>
    </mat-toolbar>
    <div class="content-area">
      <router-outlet></router-outlet>
    </div>
  </mat-sidenav-content>
</mat-sidenav-container>
  `,
  styles: [`
    .app-container { height: 100vh; }
    .sidenav { width: 240px; background: #1a237e; color: white; }
    .sidenav-header { padding: 24px 16px; display: flex; align-items: center; gap: 10px; border-bottom: 1px solid rgba(255,255,255,0.1); }
    .logo-icon { font-size: 32px; width: 32px; height: 32px; color: #90caf9; }
    .logo-text { font-size: 1.1rem; font-weight: 600; color: white; }
    .sidenav ::ng-deep .mat-mdc-list-item { color: rgba(255,255,255,0.8) !important; }
    .sidenav ::ng-deep .active-link { background: rgba(255,255,255,0.15) !important; color: white !important; border-radius: 4px; }
    .main-content { display: flex; flex-direction: column; }
    .toolbar { position: sticky; top: 0; z-index: 100; }
    .toolbar-title { font-size: 1.1rem; }
    .content-area { flex: 1; overflow-y: auto; background: #f5f5f5; }
  `]
})
export class AppComponent {}
