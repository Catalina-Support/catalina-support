import {
  Component,
  ElementRef,
  OnDestroy,
  effect,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';
import { DomSanitizer, type SafeResourceUrl } from '@angular/platform-browser';

import { TranslationService } from '../../core/i18n/translation.service';
import { BrandService } from '../../core/services/brand.service';
import { Button } from '../../shared/components/button';
import { Dialog } from '../../shared/components/dialog';
import { Field } from '../../shared/components/field';
import { TextArea } from '../../shared/components/text-area';
import { ToastService } from '../../shared/components/toast';
import { errorKey } from '../../shared/errors';
import { dateHour, nameOf } from './tags';
import {
  TicketsService,
  type StoryInput,
  type StorySignature,
  type Ticket,
  type UserStory,
} from './tickets.service';

interface SignatureGroup {
  readonly version: number;
  readonly signatures: readonly StorySignature[];
}

interface ViewerFile {
  readonly url: string;
  readonly frame: SafeResourceUrl;
  readonly blob: Blob;
  readonly name: string;
}

/** Open the PDF fitted to the viewer so a portrait page is not cropped into a wide strip. */
const PDF_VIEW = '#view=Fit&page=1';

/**
 * The user stories of a Development ticket: documentation, progress and signed PDF evidence.
 *
 * The component only paints the section on Development main tickets. The server still authorizes
 * every request; the capabilities it returns decide which buttons are offered.
 */
@Component({
  selector: 'app-ticket-stories',
  imports: [Button, Dialog, Field, TextArea],
  templateUrl: './ticket-stories.html',
})
export class TicketStories implements OnDestroy {
  readonly ticket = input.required<Ticket>();

  private readonly tickets = inject(TicketsService);
  private readonly texts = inject(TranslationService);
  private readonly brand = inject(BrandService);
  private readonly toast = inject(ToastService);
  private readonly sanitizer = inject(DomSanitizer);
  private readonly signFileInput = viewChild<ElementRef<HTMLInputElement>>('signFileInput');

  protected readonly stories = signal<readonly UserStory[]>([]);
  protected readonly canCreate = signal(false);
  protected readonly loading = signal(false);
  protected readonly working = signal(false);
  protected readonly loadError = signal('');

  protected readonly formOpen = signal(false);
  protected readonly editingId = signal<number | null>(null);
  protected readonly formTitle = signal('');
  protected readonly formRole = signal('');
  protected readonly formWant = signal('');
  protected readonly formReason = signal('');
  protected readonly formAcceptanceCriteria = signal('');
  protected readonly formError = signal('');

  protected readonly deleting = signal<UserStory | null>(null);
  protected readonly signing = signal<UserStory | null>(null);
  protected readonly signFile = signal<File | null>(null);
  protected readonly signPassword = signal('');
  protected readonly signError = signal('');
  protected readonly revoking = signal<UserStory | null>(null);
  protected readonly revokeComment = signal('');
  protected readonly revokeError = signal('');
  protected readonly viewer = signal<ViewerFile | null>(null);

  private loadedNumber = '';

  constructor() {
    effect(() => {
      const ticket = this.ticket();
      if (!this.isDevelopment(ticket)) {
        this.loadedNumber = '';
        this.stories.set([]);
        this.canCreate.set(false);
        return;
      }
      if (ticket.number === this.loadedNumber) {
        return;
      }
      this.loadedNumber = ticket.number;
      void this.reload(ticket.number);
    });
  }

  ngOnDestroy(): void {
    this.closeViewer();
  }

  protected t() {
    return this.texts.texts();
  }

  protected isDevelopment(ticket: Ticket): boolean {
    return !ticket.internal && ticket.requestType === 'development';
  }

  protected when(iso: string | undefined): string {
    return dateHour(iso, this.texts.language(), this.brand.zoneTime());
  }

  protected personName(person: { name: string; lastName: string } | undefined): string {
    return nameOf(person);
  }

  protected roleLabel(role: string): string {
    return role === 'developer'
      ? this.t().tickets.historiaFirmaDesarrollador
      : this.t().tickets.historiaFirmaSolicitante;
  }

  protected signatureGroups(story: UserStory): readonly SignatureGroup[] {
    const groups = new Map<number, StorySignature[]>();
    for (const signature of story.signatures) {
      const list = groups.get(signature.documentVersion) ?? [];
      list.push(signature);
      groups.set(signature.documentVersion, list);
    }

    return [...groups.entries()]
      .sort(([left], [right]) => left - right)
      .map(([version, signatures]) => ({ version, signatures }));
  }

  protected revokedByName(signature: StorySignature): string {
    return signature.revokedBy ? nameOf(signature.revokedBy) : this.t().tickets.historiaFirmaAdministrador;
  }

  protected openCreate(): void {
    this.editingId.set(null);
    this.formTitle.set('');
    this.formRole.set('');
    this.formWant.set('');
    this.formReason.set('');
    this.formAcceptanceCriteria.set('');
    this.formError.set('');
    this.formOpen.set(true);
  }

  protected openEdit(story: UserStory): void {
    this.editingId.set(story.id);
    this.formTitle.set(story.title);
    this.formRole.set(story.role);
    this.formWant.set(story.want);
    this.formReason.set(story.reason);
    this.formAcceptanceCriteria.set(story.acceptanceCriteria);
    this.formError.set('');
    this.formOpen.set(true);
  }

  protected closeForm(): void {
    this.formOpen.set(false);
    this.formError.set('');
  }

  protected async saveForm(): Promise<void> {
    const input: StoryInput = {
      title: this.formTitle(),
      role: this.formRole(),
      want: this.formWant(),
      reason: this.formReason(),
      acceptanceCriteria: this.formAcceptanceCriteria(),
    };
    if (!input.title.trim()) {
      this.formError.set(this.texts.error('tickets.story.titleRequired'));
      return;
    }

    this.working.set(true);
    this.formError.set('');
    try {
      const number = this.ticket().number;
      if (this.editingId() === null) {
        await this.tickets.createStory(number, input);
      } else {
        await this.tickets.editStory(number, this.editingId()!, input);
      }
      const editing = this.editingId() !== null;
      this.closeForm();
      await this.reload(number);
      this.toast.show({
        variant: 'exito',
        text: editing ? this.t().tickets.historiaGuardada : this.t().tickets.historiaCreada,
      });
    } catch (error) {
      this.formError.set(this.texts.error(errorKey(error)));
    } finally {
      this.working.set(false);
    }
  }

  protected async toggleDone(story: UserStory, done: boolean): Promise<void> {
    if (!story.capabilities.canToggleDone) {
      return;
    }
    this.working.set(true);
    try {
      await this.tickets.setStoryDone(this.ticket().number, story.id, done);
      await this.reload();
      this.toast.show({
        variant: 'exito',
        text: done ? this.t().tickets.historiaHechaAviso : this.t().tickets.historiaNoHechaAviso,
      });
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected openDelete(story: UserStory): void {
    this.deleting.set(story);
  }

  protected closeDelete(): void {
    this.deleting.set(null);
  }

  protected async confirmDelete(): Promise<void> {
    const story = this.deleting();
    if (!story) {
      return;
    }
    this.working.set(true);
    try {
      await this.tickets.deleteStory(this.ticket().number, story.id);
      this.closeDelete();
      await this.reload();
      this.toast.show({ variant: 'exito', text: this.t().tickets.historiaEliminada });
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected openSign(story: UserStory): void {
    this.signFile.set(null);
    this.signPassword.set('');
    this.signError.set('');
    this.signing.set(story);
    const input = this.signFileInput()?.nativeElement;
    if (input) {
      input.value = '';
    }
  }

  protected closeSign(): void {
    this.signing.set(null);
    this.signFile.set(null);
    this.signPassword.set('');
    this.signError.set('');
  }

  protected chooseSignFile(event: Event): void {
    const input = event.target as HTMLInputElement;
    this.signFile.set(input.files?.[0] ?? null);
    this.signError.set('');
  }

  protected async confirmSign(): Promise<void> {
    const story = this.signing();
    if (!story) {
      return;
    }
    const file = this.signFile();
    if (!file) {
      this.signError.set(this.t().tickets.historiaFirmaArchivoRequerido);
      return;
    }
    if (!this.signPassword()) {
      this.signError.set(this.texts.error('tickets.story.signature.passwordRequired'));
      return;
    }

    this.working.set(true);
    this.signError.set('');
    try {
      await this.tickets.signStory(this.ticket().number, story.id, file, this.signPassword());
      this.closeSign();
      await this.reload();
      this.toast.show({ variant: 'exito', text: this.t().tickets.historiaFirmada });
    } catch (error) {
      this.signError.set(this.texts.error(errorKey(error)));
    } finally {
      this.working.set(false);
    }
  }

  protected openRevoke(story: UserStory): void {
    this.revoking.set(story);
    this.revokeComment.set('');
    this.revokeError.set('');
  }

  protected closeRevoke(): void {
    this.revoking.set(null);
    this.revokeComment.set('');
    this.revokeError.set('');
  }

  protected async confirmRevoke(): Promise<void> {
    const story = this.revoking();
    if (!story) {
      return;
    }
    if (!this.revokeComment().trim()) {
      this.revokeError.set(this.texts.error('tickets.story.revocation.commentRequired'));
      return;
    }

    this.working.set(true);
    this.revokeError.set('');
    try {
      await this.tickets.revokeStorySignatures(this.ticket().number, story.id, this.revokeComment());
      this.closeRevoke();
      await this.reload();
      this.toast.show({ variant: 'exito', text: this.t().tickets.historiaRevocadaBien });
    } catch (error) {
      this.revokeError.set(this.texts.error(errorKey(error)));
    } finally {
      this.working.set(false);
    }
  }

  protected async openPreview(story: UserStory): Promise<void> {
    this.working.set(true);
    try {
      const blob = await this.tickets.storyPDF(this.ticket().number, story.id);
      this.openViewer(blob, `historia-${story.id}.pdf`);
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected async downloadSignature(story: UserStory, signature: StorySignature): Promise<void> {
    try {
      const blob = await this.tickets.storySignatureFile(this.ticket().number, story.id, signature.id);
      this.downloadBlob(blob, `historia-${story.id}-firma-${signature.id}.pdf`);
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    }
  }

  protected downloadOfViewer(): void {
    const viewer = this.viewer();
    if (viewer) {
      this.downloadBlob(viewer.blob, viewer.name);
    }
  }

  protected openInTab(): void {
    const viewer = this.viewer();
    if (viewer) {
      window.open(viewer.url + PDF_VIEW, '_blank', 'noopener');
    }
  }

  protected closeViewer(): void {
    const viewer = this.viewer();
    if (viewer) {
      URL.revokeObjectURL(viewer.url);
    }
    this.viewer.set(null);
  }

  private async reload(number = this.ticket().number): Promise<void> {
    this.loading.set(true);
    this.loadError.set('');
    try {
      const response = await this.tickets.stories(number);
      if (number === this.ticket().number) {
        this.stories.set(response.stories);
        this.canCreate.set(response.canCreate);
      }
    } catch (error) {
      if (number === this.ticket().number) {
        this.loadError.set(this.texts.error(errorKey(error)));
      }
    } finally {
      this.loading.set(false);
    }
  }

  private openViewer(blob: Blob, name: string): void {
    this.closeViewer();
    const url = URL.createObjectURL(blob);
    this.viewer.set({
      url,
      frame: this.sanitizer.bypassSecurityTrustResourceUrl(url + PDF_VIEW),
      blob,
      name,
    });
  }

  private downloadBlob(blob: Blob, name: string): void {
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    anchor.href = url;
    anchor.download = name;
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
}
