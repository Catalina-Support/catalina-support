import { Injectable } from '@angular/core';

export interface PendingAttachment {
  readonly file: File;
  readonly commentID: number | undefined;
}

/** Keeps failed uploads while the ticket reloads after publishing the comment. */
@Injectable({ providedIn: 'root' })
export class PendingAttachments {
  private readonly byTicket = new Map<string, readonly PendingAttachment[]>();

  of(ticket: string): readonly PendingAttachment[] {
    return this.byTicket.get(ticket) ?? [];
  }

  set(ticket: string, files: readonly PendingAttachment[]): void {
    if (files.length) this.byTicket.set(ticket, files);
    else this.byTicket.delete(ticket);
  }

  clear(ticket: string): void {
    this.byTicket.delete(ticket);
  }
}
