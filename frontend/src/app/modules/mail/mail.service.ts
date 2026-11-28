import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** A marker that email accepts. */
export interface Marker {
  readonly name: string;
  /** Whether it is one of those that should be there: the link, the number. */
  readonly essential: boolean;
}

/** An email template, as the backend describes it (`docs/modules/mail.md`, section 3). */
export interface Template {
  readonly key: string;
  readonly language: string;
  readonly subject: string;
  readonly body: string;
  /** Whether its text differs from the factory one. */
  readonly edited: boolean;
  readonly updatedAt?: string;
  readonly markers?: readonly Marker[];
  /** The essential markers that are **not** in today's text. */
  readonly missing?: readonly string[];
}

/** The email already rendered, with its sample data. */
export interface ViewPreview {
  readonly subject: string;
  readonly body: string;
  readonly text: string;
}

/** What saving and restoring return: the template, and what it is missing if anything is missing. */
interface ResponseOfTemplate {
  readonly template: Template;
  readonly missing?: readonly string[];
}

/**
 * The only service of the frontend `mail` module.
 *
 * **All module calls go through here**, and they all go to `/api/mail/**`: it is the hard modularity
 * rule (`docs/arquitectura.md`, section 4). That is why the editor screen lives in this module
 * and Settings only links to it (`docs/modules/mail.md`, decision 15).
 */
@Injectable({ providedIn: 'root' })
export class MailService {
  private readonly http = inject(HttpClient);

  /** The twenty-eight rows: fourteen emails in two languages. */
  async list(): Promise<readonly Template[]> {
    const response = await firstValueFrom(
      this.http.get<{ templates: readonly Template[] }>('/api/mail/templates'),
    );

    return response.templates;
  }

  /** Saves the text of a template. The backend validates the markers. */
  save(
    key: string,
    language: string,
    subject: string,
    body: string,
  ): Promise<ResponseOfTemplate> {
    return firstValueFrom(
      this.http.put<ResponseOfTemplate>(`/api/mail/templates/${key}/${language}`, {
        subject,
        body,
      }),
    );
  }

  /** Returns the template to its factory text. */
  restore(key: string, language: string): Promise<ResponseOfTemplate> {
    return firstValueFrom(
      this.http.post<ResponseOfTemplate>(`/api/mail/templates/${key}/${language}/reset`, {}),
    );
  }

  /**
   * The email already rendered, with sample data.
   *
   * **The draft** being written is sent, not what is saved: the preview is there to
   * decide before saving, and it also warns about a made-up marker at the moment it is written.
   */
  preview(
    key: string,
    language: string,
    subject: string,
    body: string,
  ): Promise<ViewPreview> {
    return firstValueFrom(
      this.http.post<ViewPreview>(`/api/mail/templates/${key}/${language}/preview`, {
        subject,
        body,
      }),
    );
  }

  /** Sends a test **to the requester's email**, which is the only thing the endpoint accepts. */
  sendTest(key: string, language: string): Promise<{ sentTo: string }> {
    return firstValueFrom(
      this.http.post<{ sentTo: string }>(`/api/mail/templates/${key}/${language}/test`, {}),
    );
  }
}
