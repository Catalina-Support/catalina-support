import { Component, input, output } from '@angular/core';

/** An attachment, as reported by the API (`docs/modules/tickets.md`, section 2.3). */
export interface TicketAttachment {
  readonly id: number;
  readonly filename: string;
  readonly contentType: string;
  readonly size: number;
  readonly commentId?: number;
  readonly uploadedBy?: { name: string; lastName: string };
  readonly createdAt: string;
}

/**
 * Attachment: one from the inventory of custom components, **with its preview**
 * (`docs/interface-and-experience.md`, section 6.3).
 *
 * It shows **the name and size before downloading** (section 8): nobody should have to download 20 MB
 * to find out what it was. And it offers **to view** what can be viewed —images and PDFs— because
 * opening a screenshot inside the ticket is what happens 90% of the time.
 *
 * **It downloads nothing on its own.** Saving a file or showing it is the screen's job, and this
 * component lives in `shared`, which cannot depend on any module: it emits what was requested and the
 * caller takes care of it.
 */
@Component({
  selector: 'app-attachment',
  template: `
    <div
      class="flex flex-wrap items-center gap-2 rounded-md border border-borde bg-superficie px-2 py-1.5"
    >
      <span class="truncate text-sm text-texto" [attr.title]="attachment().filename">
        {{ attachment().filename }}
      </span>

      <span class="text-xs text-apagado">{{ size() }}</span>

      @if (canBeViewed()) {
        <button
          type="button"
          class="ml-auto inline-flex min-h-9 items-center rounded-md border border-borde-fuerte px-2 text-sm text-texto hover:bg-superficie-suave"
          (click)="view.emit(attachment())"
        >
          {{ viewText() }}
        </button>
      }

      <button
        type="button"
        class="inline-flex min-h-9 items-center rounded-md border border-borde-fuerte px-2 text-sm text-texto hover:bg-superficie-suave"
        [class.ml-auto]="!canBeViewed()"
        (click)="download.emit(attachment())"
      >
        {{ downloadText() }}
      </button>
    </div>
  `,
})
export class Attachment {
  readonly attachment = input.required<TicketAttachment>();
  /** Whether it can be viewed inside the ticket: the screen says so, since it knows the type list. */
  readonly previewable = input(false);
  readonly viewText = input.required<string>();
  readonly downloadText = input.required<string>();

  readonly view = output<TicketAttachment>();
  readonly download = output<TicketAttachment>();

  protected canBeViewed(): boolean {
    return this.previewable();
  }

  /** The size in a readable form: "203 KB", "1.2 MB". */
  protected size(): string {
    const bytes = this.attachment().size;

    if (bytes < 1024) {
      return `${bytes} B`;
    }
    if (bytes < 1024 * 1024) {
      return `${Math.round(bytes / 1024)} KB`;
    }

    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  }
}
