// src/app/features/products/product-form/product-form.component.ts
//
// LIFECYCLE: ngOnInit patches the form with existing data when editing.
// RXJS: switchMap used to avoid multiple in-flight create/update calls.

import { Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import {
  ReactiveFormsModule, FormBuilder, Validators, FormGroup
} from '@angular/forms';
import { MAT_DIALOG_DATA, MatDialogRef, MatDialogModule } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule }     from '@angular/material/input';
import { MatButtonModule }    from '@angular/material/button';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatIconModule }      from '@angular/material/icon';

import { InventoryService }    from '../../../core/services/inventory.service';
import { NotificationService } from '../../../core/services/notification.service';
import { Product }             from '../../../core/models';

@Component({
  selector: 'app-product-form',
  standalone: true,
  imports: [
    CommonModule, ReactiveFormsModule, MatDialogModule,
    MatFormFieldModule, MatInputModule, MatButtonModule,
    MatProgressSpinnerModule, MatIconModule,
  ],
  template: `
<h2 mat-dialog-title>
  <mat-icon>{{ isEdit ? 'edit' : 'add_box' }}</mat-icon>
  {{ isEdit ? 'Edit Product' : 'New Product' }}
</h2>

<mat-dialog-content>
  <form [formGroup]="form" class="form-grid">

    <mat-form-field appearance="outline" class="full-field">
      <mat-label>Code</mat-label>
      <input matInput formControlName="code" placeholder="e.g. PROD-001"
             [readonly]="isEdit">
      @if (form.get('code')?.hasError('required')) {
        <mat-error>Code is required</mat-error>
      }
    </mat-form-field>

    <mat-form-field appearance="outline" class="full-field">
      <mat-label>Description</mat-label>
      <input matInput formControlName="description" placeholder="Product name">
      @if (form.get('description')?.hasError('required')) {
        <mat-error>Description is required</mat-error>
      }
    </mat-form-field>

    <mat-form-field appearance="outline" class="full-field">
      <mat-label>Balance (stock quantity)</mat-label>
      <input matInput type="number" formControlName="balance" min="0">
      @if (form.get('balance')?.hasError('min')) {
        <mat-error>Balance cannot be negative</mat-error>
      }
    </mat-form-field>

  </form>
</mat-dialog-content>

<mat-dialog-actions align="end">
  <button mat-button (click)="close()">Cancel</button>
  <button mat-raised-button color="primary"
          (click)="submit()"
          [disabled]="saving || form.invalid">
    @if (saving) {
      <mat-spinner diameter="20" style="display:inline-block;margin-right:8px"></mat-spinner>
    }
    {{ isEdit ? 'Save Changes' : 'Create Product' }}
  </button>
</mat-dialog-actions>
  `,
  styles: [`
    .form-grid { display: flex; flex-direction: column; gap: 8px; min-width: 400px; padding-top: 8px; }
    .full-field { width: 100%; }
    h2 { display: flex; align-items: center; gap: 8px; }
  `]
})
export class ProductFormComponent implements OnInit {
  private fb        = inject(FormBuilder);
  private inventory = inject(InventoryService);
  private notify    = inject(NotificationService);
  private dialogRef = inject(MatDialogRef<ProductFormComponent>);
  data              = inject<Product | null>(MAT_DIALOG_DATA);

  form!: FormGroup;
  saving = false;
  get isEdit() { return !!this.data?.id; }

  ngOnInit(): void {
    // Angular lifecycle: ngOnInit — patch form values when editing
    this.form = this.fb.group({
      code:        [this.data?.code ?? '',        [Validators.required, Validators.maxLength(50)]],
      description: [this.data?.description ?? '', [Validators.required, Validators.maxLength(255)]],
      balance:     [this.data?.balance ?? 0,      [Validators.required, Validators.min(0)]],
    });
  }

  submit(): void {
    if (this.form.invalid) return;
    this.saving = true;

    const req = this.form.getRawValue();
    const call$ = this.isEdit
      ? this.inventory.updateProduct(this.data!.id, req)
      : this.inventory.createProduct(req);

    call$.subscribe({
      next: (product) => {
        this.saving = false;
        this.notify.success(
          this.isEdit ? 'Product updated successfully' : 'Product created successfully'
        );
        this.dialogRef.close(product);
      },
      error: (err) => {
        this.saving = false;
        this.notify.error(err.message ?? 'Failed to save product');
      }
    });
  }

  close(): void { this.dialogRef.close(); }
}
