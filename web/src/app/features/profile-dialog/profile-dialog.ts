import { Component, inject, signal } from '@angular/core';
import { FormField, form, maxLength, required, submit } from '@angular/forms/signals';
import { MatButtonModule } from '@angular/material/button';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';

import { Profile, ProfileInput } from '../../core/models';

export interface ProfileDialogData {
  profile?: Profile;
}

@Component({
  selector: 'app-profile-dialog',
  imports: [
    FormField,
    MatButtonModule,
    MatDialogModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
  ],
  templateUrl: './profile-dialog.html',
  styleUrl: './profile-dialog.scss',
})
export class ProfileDialog {
  private readonly dialogRef = inject(MatDialogRef<ProfileDialog, ProfileInput>);
  protected readonly data = inject<ProfileDialogData>(MAT_DIALOG_DATA);
  protected readonly model = signal<ProfileInput>({
    name: this.data.profile?.name ?? '',
    description: this.data.profile?.description ?? '',
  });
  protected readonly profileForm = form(this.model, (schema) => {
    required(schema.name, { message: 'Name is required' });
    maxLength(schema.name, 120, { message: 'Name must be 120 characters or fewer' });
    maxLength(schema.description, 4000, {
      message: 'Description must be 4,000 characters or fewer',
    });
  });

  protected save(event: SubmitEvent): void {
    event.preventDefault();
    submit(this.profileForm, async () => {
      this.dialogRef.close({
        name: this.model().name.trim(),
        description: this.model().description.trim(),
      });
    });
  }
}
