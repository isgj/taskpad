import { Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatMenuModule } from '@angular/material/menu';
import { MatSelectModule } from '@angular/material/select';
import { MatSidenavModule } from '@angular/material/sidenav';
import { MatSnackBarModule } from '@angular/material/snack-bar';
import { MatToolbarModule } from '@angular/material/toolbar';
import { MatTooltipModule } from '@angular/material/tooltip';
import { RouterOutlet } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { Profile, ProfileInput } from './core/models';
import { ProfileStore } from './core/profile-store';
import { ThemeMode, ThemeService } from './core/theme.service';
import {
  ConfirmationDialog,
  ConfirmationDialogData,
} from './features/confirmation-dialog/confirmation-dialog';
import { LogDrawer } from './features/log-drawer/log-drawer';
import { ProfileDialog, ProfileDialogData } from './features/profile-dialog/profile-dialog';

@Component({
  selector: 'app-root',
  imports: [
    LogDrawer,
    MatButtonModule,
    MatFormFieldModule,
    MatIconModule,
    MatMenuModule,
    MatSelectModule,
    MatSidenavModule,
    MatSnackBarModule,
    MatToolbarModule,
    MatTooltipModule,
    RouterOutlet,
  ],
  templateUrl: './app.html',
  styleUrl: './app.scss',
})
export class App {
  protected readonly store = inject(ProfileStore);
  protected readonly theme = inject(ThemeService);
  protected readonly createProfileOptionValue = '__create_profile__';
  protected readonly themeOptions = THEME_OPTIONS;
  protected readonly themeIcon = computed(
    () => THEME_OPTIONS.find((option) => option.value === this.theme.mode())!.icon,
  );
  protected readonly themeLabel = computed(
    () => THEME_OPTIONS.find((option) => option.value === this.theme.mode())!.label,
  );
  protected readonly runDrawerWidth = signal(readRunDrawerWidth());
  private readonly dialogs = inject(MatDialog);
  private resizePointerId: number | null = null;
  private resizeStartWidth = 0;
  private resizeStartX = 0;

  constructor() {
    void this.store.initialize();
  }

  protected selectProfile(value: string): void {
    if (value === this.createProfileOptionValue) {
      void this.createProfile();
      return;
    }
    this.store.selectProfile(value);
  }

  protected async createProfile(): Promise<void> {
    const result = await firstValueFrom(
      this.dialogs
        .open<ProfileDialog, ProfileDialogData, ProfileInput>(ProfileDialog, {
          data: {},
          width: '34rem',
        })
        .afterClosed(),
    );
    if (result) {
      await this.store.createProfile(result);
    }
  }

  protected async editProfile(profile: Profile): Promise<void> {
    const result = await firstValueFrom(
      this.dialogs
        .open<ProfileDialog, ProfileDialogData, ProfileInput>(ProfileDialog, {
          data: { profile },
          width: '34rem',
        })
        .afterClosed(),
    );
    if (result) {
      await this.store.updateProfileById(profile.id, result);
    }
  }

  protected async deleteProfile(profile: Profile): Promise<void> {
    const confirmed = await firstValueFrom(
      this.dialogs
        .open<ConfirmationDialog, ConfirmationDialogData, boolean>(ConfirmationDialog, {
          data: {
            title: 'Delete profile?',
            message: `“${profile.name}” and all of its tasks will be permanently deleted.`,
            confirmLabel: 'Delete profile',
            confirmIcon: 'delete',
            destructive: true,
          },
          width: '30rem',
          maxWidth: 'calc(100vw - 2rem)',
        })
        .afterClosed(),
    );
    if (confirmed) {
      await this.store.deleteProfile(profile.id);
    }
  }

  protected stopProfileOptionEvent(event: Event): void {
    event.stopPropagation();
  }

  protected selectTheme(mode: ThemeMode): void {
    this.theme.setMode(mode);
  }

  protected startDrawerResize(event: PointerEvent): void {
    if (event.button !== 0) {
      return;
    }
    const handle = event.currentTarget as HTMLElement;
    const drawer = handle.closest('.run-drawer');
    this.resizePointerId = event.pointerId;
    this.resizeStartX = event.clientX;
    this.resizeStartWidth = drawer?.getBoundingClientRect().width ?? this.runDrawerWidth();
    handle.setPointerCapture(event.pointerId);
    event.preventDefault();
  }

  protected resizeDrawer(event: PointerEvent): void {
    if (event.pointerId !== this.resizePointerId) {
      return;
    }
    this.runDrawerWidth.set(
      clampRunDrawerWidth(this.resizeStartWidth + this.resizeStartX - event.clientX),
    );
    event.preventDefault();
  }

  protected finishDrawerResize(event: PointerEvent): void {
    if (event.pointerId !== this.resizePointerId) {
      return;
    }
    const handle = event.currentTarget as HTMLElement;
    if (handle.hasPointerCapture(event.pointerId)) {
      handle.releasePointerCapture(event.pointerId);
    }
    this.resizePointerId = null;
    persistRunDrawerWidth(this.runDrawerWidth());
  }

  protected resizeDrawerWithKeyboard(event: KeyboardEvent): void {
    const limits = runDrawerWidthLimits();
    let width: number;
    switch (event.key) {
      case 'ArrowLeft':
        width = this.runDrawerWidth() + DRAWER_RESIZE_STEP;
        break;
      case 'ArrowRight':
        width = this.runDrawerWidth() - DRAWER_RESIZE_STEP;
        break;
      case 'Home':
        width = limits.min;
        break;
      case 'End':
        width = limits.max;
        break;
      default:
        return;
    }
    event.preventDefault();
    this.runDrawerWidth.set(clampRunDrawerWidth(width));
    persistRunDrawerWidth(this.runDrawerWidth());
  }

  protected minRunDrawerWidth(): number {
    return runDrawerWidthLimits().min;
  }

  protected maxRunDrawerWidth(): number {
    return runDrawerWidthLimits().max;
  }
}

const DEFAULT_RUN_DRAWER_WIDTH = 896;
const MIN_RUN_DRAWER_WIDTH = 512;
const DRAWER_VIEWPORT_GUTTER = 64;
const DRAWER_RESIZE_STEP = 32;
const RUN_DRAWER_WIDTH_KEY = 'taskpad.runDrawerWidth';
const THEME_OPTIONS: ReadonlyArray<{
  value: ThemeMode;
  label: string;
  icon: string;
}> = [
  { value: 'system', label: 'System', icon: 'brightness_auto' },
  { value: 'light', label: 'Light', icon: 'light_mode' },
  { value: 'dark', label: 'Dark', icon: 'dark_mode' },
];

function runDrawerWidthLimits(): { min: number; max: number } {
  const viewportWidth = window.innerWidth;
  const min = Math.min(MIN_RUN_DRAWER_WIDTH, viewportWidth);
  const max =
    viewportWidth <= MIN_RUN_DRAWER_WIDTH ? viewportWidth : viewportWidth - DRAWER_VIEWPORT_GUTTER;
  return { min, max };
}

function clampRunDrawerWidth(width: number): number {
  const limits = runDrawerWidthLimits();
  return Math.round(Math.min(limits.max, Math.max(limits.min, width)));
}

function readRunDrawerWidth(): number {
  const savedWidth = Number(localStorage.getItem(RUN_DRAWER_WIDTH_KEY));
  return clampRunDrawerWidth(
    Number.isFinite(savedWidth) && savedWidth > 0 ? savedWidth : DEFAULT_RUN_DRAWER_WIDTH,
  );
}

function persistRunDrawerWidth(width: number): void {
  localStorage.setItem(RUN_DRAWER_WIDTH_KEY, String(Math.round(width)));
}
