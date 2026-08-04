import { Component, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MAT_DIALOG_DATA, MatDialogModule } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { MatTooltipModule } from '@angular/material/tooltip';

export interface SudoPasswordDialogData {
  taskName: string;
  command: string;
}

@Component({
  selector: 'app-sudo-password-dialog',
  imports: [
    MatButtonModule,
    MatDialogModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
    MatTooltipModule,
  ],
  templateUrl: './sudo-password-dialog.html',
  styleUrl: './sudo-password-dialog.scss',
})
export class SudoPasswordDialog {
  protected readonly data = inject<SudoPasswordDialogData>(MAT_DIALOG_DATA);
  protected readonly passwordHidden = signal(true);
  protected readonly hasPassword = signal(false);

  protected togglePasswordVisibility(): void {
    this.passwordHidden.update((hidden) => !hidden);
  }

  protected updatePasswordPresence(event: Event): void {
    if (event.target instanceof HTMLInputElement) {
      this.hasPassword.set(event.target.value !== '');
    }
  }
}
