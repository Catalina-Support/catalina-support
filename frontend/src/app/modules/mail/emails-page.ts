import { Icon } from '../../shared/components/icon';
import { Component, OnDestroy, computed, effect, inject, signal } from '@angular/core';
import { DomSanitizer, type SafeHtml } from '@angular/platform-browser';
import { RouterLink } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { Notice, type ScreenMessage } from '../../shared/components/notice';
import { ToastService } from '../../shared/components/toast';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Dialog } from '../../shared/components/dialog';
import { Editor, type Insertion, type EditorTexts } from '../../shared/components/editor';
import { errorKey, markerOfError } from '../../shared/errors';
import { MailService, type Template, type ViewPreview } from './mail.service';
import { PendingChanges } from '../../core/services/pending-changes.service';

/** The two installation languages, in the order the columns are painted. */
const LANGUAGES = ['es', 'en'] as const;

type Language = (typeof LANGUAGES)[number];

/** What is being written in one language, not saved yet. */
interface Draft {
  subject: string;
  body: string;
}

/** How long is waited after the last keystroke before asking for the preview. */
const WAIT_OF_VIEW_PREVIEW = 700;

/**
 * The email editor: the screen of the `mail` module.
 *
 * **Settings leads here**, and does not edit the emails itself: calling `/api/mail/**` from
 * `settings` would break the hard modularity rule (`docs/modules/mail.md`, decision 15).
 *
 * The fourteen emails on the left, and the chosen one on the right **in the installation's language**,
 * using the full width available. The editor shows the language that is active in the installation.
 *
 * **The backend renders the preview** with the sample data from the test, and it is requested with the
 * draft being written: this way it warns about the made-up marker **while it is being written**, and not
 * when the email has already gone out.
 */
@Component({
  selector: 'app-emails-page',
  imports: [RouterLink, Notice, Button, Field, Dialog, Editor, Icon],
  templateUrl: './emails-page.html',
})
export class EmailsPage implements OnDestroy {
  private readonly mail = inject(MailService);
  private readonly texts = inject(TranslationService);
  private readonly toast = inject(ToastService);
  private readonly pendingChanges = inject(PendingChanges);
  private readonly sanitizer = inject(DomSanitizer);

  protected readonly templates = signal<readonly Template[]>([]);
  protected readonly chosen = signal('ticket.created');
  protected readonly loading = signal(true);
  protected readonly working = signal(false);
  protected readonly message = signal<ScreenMessage | null>(null);

  /** What is being written, by language. */
  protected readonly drafts = signal<Record<string, Draft>>({
    es: { subject: '', body: '' },
    en: { subject: '', body: '' },
  });

  /** The preview for each language, already rendered by the backend. */
  protected readonly views = signal<Record<string, ViewPreview | null>>({ es: null, en: null });

  /**
   * The same previews as documents for the iframe, computed only when the backend answers:
   * a new `SafeHtml` on every change detection would make the iframe reload on every cycle.
   */
  private readonly previewDocuments = computed<Record<string, SafeHtml>>(() => {
    const documents: Record<string, SafeHtml> = {};
    for (const [language, view] of Object.entries(this.views())) {
      if (view) {
        documents[language] = this.sanitizer.bypassSecurityTrustHtml(view.body);
      }
    }
    return documents;
  });

  /** The language waiting for confirmation to go back to the factory text. */
  protected readonly restoring = signal<string>('');
  protected readonly filterText = signal('');
  protected readonly activeTab = signal<Record<string, 'editor' | 'preview'>>({
    es: 'editor',
    en: 'editor',
  });

  private timers: Record<string, ReturnType<typeof setTimeout> | null> = {
    es: null,
    en: null,
  };

  /** The installation has one active language: the editor shows only that version. */
  protected readonly languages = [this.texts.language()] as const;

  /** The templates, one per key in the active language. */
  protected readonly emails = computed(() => {
    const seen = new Set<string>();
    const query = this.filterText().trim().toLowerCase();

    return this.templates().filter((template) => {
      if (seen.has(template.key)) {
        return false;
      }
      seen.add(template.key);
      return !query || this.name(template.key).toLowerCase().includes(query);
    });
  });

  /** The markers of that email, which are the same in both languages. */
  protected readonly markers = computed<readonly Insertion[]>(() => {
    const template = this.templateOf('es');
    if (!template?.markers) {
      return [];
    }

    return template.markers.map((marker) => ({
      label: `{{${marker.name}}}`,
      value: `{{${marker.name}}}`,
      help: marker.essential
        ? `${marker.name} · ${this.t().correos.marcadorImprescindible}`
        : marker.name,
    }));
  });

  /** Whether that template is edited: the backend says so by comparing the text. */
  protected readonly edited = computed(() => this.templateOf('es')?.edited === true);

  hasPendingChanges(): boolean {
    return this.languages.some((language) => {
      const template = this.templateOf(language);
      const draft = this.drafts()[language];
      return (
        !!template &&
        !!draft &&
        (draft.subject !== template.subject || draft.body !== template.body)
      );
    });
  }

  constructor() {
    effect(() => this.pendingChanges.mark('mail', this.hasPendingChanges()));
    void this.load();
  }

  ngOnDestroy(): void {
    this.pendingChanges.mark('mail', false);
  }

  protected t() {
    return this.texts.texts();
  }

  protected tabOf(language: string): 'editor' | 'preview' {
    return this.activeTab()[language] ?? 'editor';
  }

  protected setTab(language: string, tab: 'editor' | 'preview'): void {
    this.activeTab.update((tabs) => ({ ...tabs, [language]: tab }));
  }

  /** What an email is called in the interface: "New ticket, to the technician". */
  protected name(key: string): string {
    const names = this.t().plantillas as Record<string, string>;
    return names[key] ?? key;
  }

  /** The language name, in its own language. */
  protected language(language: string): string {
    return language === 'en' ? 'English' : 'Español';
  }

  protected marker(language: string): string {
    return this.t().correos[language === 'en' ? 'idiomaEn' : 'idiomaEs'];
  }

  protected subjectOf(language: string): string {
    return this.drafts()[language]?.subject ?? '';
  }

  protected bodyOf(language: string): string {
    return this.drafts()[language]?.body ?? '';
  }

  protected viewOf(language: string): ViewPreview | null {
    return this.views()[language] ?? null;
  }

  /**
   * The rendered email as a document for the preview iframe. The backend returns the complete
   * HTML document, so it is rendered isolated: the app's styles cannot change its width, its
   * margins or the height of its bars.
   */
  protected previewDocument(language: string): SafeHtml {
    return this.previewDocuments()[language] ?? '';
  }

  /** What that language is missing: the essential markers that are not in its text. */
  protected missing(language: string): string {
    const template = this.templateOf(language);
    if (!template?.missing?.length) {
      return '';
    }

    return template.missing.join(', ');
  }

  protected editorTexts(): EditorTexts {
    return {
      toolbar: this.t().correos.barraDeFormato,
      bold: this.t().correos.negrita,
      italic: this.t().correos.cursiva,
      list: this.t().correos.lista,
      link: this.t().correos.enlace,
      viewPreview: this.t().correos.vistaPrevia,
    };
  }

  /** Changes email: its two languages and its two previews are fetched. */
  protected async choose(key: string): Promise<void> {
    this.chosen.set(key);
    this.message.set(null);
    this.putDrafts();
    await this.requestViews();
  }

  /** Writes in one language, and requests the preview when typing stops. */
  protected write(language: string, field: 'subject' | 'body', value: string): void {
    this.drafts.update((drafts) => ({
      ...drafts,
      [language]: { ...drafts[language], [field]: value },
    }));

    if (this.timers[language]) {
      clearTimeout(this.timers[language]!);
    }

    this.timers[language] = setTimeout(() => void this.requestView(language), WAIT_OF_VIEW_PREVIEW);
  }

  protected async save(language: string): Promise<void> {
    const draft = this.drafts()[language];
    if (!draft) {
      return;
    }

    this.working.set(true);
    this.toast.close();

    try {
      const response = await this.mail.save(this.chosen(), language, draft.subject, draft.body);

      this.putTemplate(response.template, response.missing);
      this.toast.show({ variant: 'exito', text: this.t().correos.guardado });
      await this.requestView(language);
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.working.set(false);
    }
  }

  /** Going back to the factory one asks first: the text there now is lost. */
  protected async restore(): Promise<void> {
    const language = this.restoring();
    if (!language) {
      return;
    }

    this.restoring.set('');
    this.working.set(true);
    this.toast.close();

    try {
      const response = await this.mail.restore(this.chosen(), language);
      this.putTemplate(response.template, response.missing);
      this.toast.show({ variant: 'exito', text: this.t().correos.restaurarHecho });
      await this.requestView(language);
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.working.set(false);
    }
  }

  /** Sends a test **to your own email**: it is the only thing the endpoint accepts. */
  protected async sendTest(language: string): Promise<void> {
    this.working.set(true);
    this.toast.close();

    try {
      const response = await this.mail.sendTest(this.chosen(), language);
      this.toast.show({
        variant: 'exito',
        text: this.t().correos.pruebaEnviada.replace('{correo}', response.sentTo),
      });
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.working.set(false);
    }
  }

  private templateOf(language: string): Template | undefined {
    return this.templates().find(
      (template) => template.key === this.chosen() && template.language === language,
    );
  }

  private putTemplate(template: Template, missing: readonly string[] | undefined): void {
    this.templates.update((templates) =>
      templates.map((current) =>
        current.key === template.key && current.language === template.language
          ? { ...template, missing: missing ?? template.missing }
          : current,
      ),
    );

    this.drafts.update((drafts) => ({
      ...drafts,
      [template.language]: { subject: template.subject, body: template.body },
    }));
  }

  private putDrafts(): void {
    const drafts: Record<string, Draft> = {};

    for (const language of LANGUAGES) {
      const template = this.templateOf(language);
      drafts[language] = {
        subject: template?.subject ?? '',
        body: template?.body ?? '',
      };
    }

    this.drafts.set(drafts);
  }

  private async requestViews(): Promise<void> {
    for (const language of LANGUAGES) {
      await this.requestView(language);
    }
  }

  /**
   * Requests the preview of the current draft.
   *
   * If the draft uses a marker that email does not accept, the backend answers with its key and
   * the notice is shown here: **it is the same notice that would be seen when saving, but before saving**.
   */
  private async requestView(language: string): Promise<void> {
    const draft = this.drafts()[language];
    if (!draft) {
      return;
    }

    try {
      const view = await this.mail.preview(this.chosen(), language, draft.subject, draft.body);

      this.views.update((views) => ({ ...views, [language]: view }));
    } catch (error) {
      this.views.update((views) => ({ ...views, [language]: null }));
      this.message.set({ variant: 'error', text: this.errorText(error) });
    }
  }

  private async load(): Promise<void> {
    this.loading.set(true);

    try {
      this.templates.set(await this.mail.list());
      this.putDrafts();
      await this.requestViews();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.loading.set(false);
    }
  }

  /** The error notice, naming the marker when the backend says which one failed. */
  private errorText(error: unknown): string {
    const text = this.texts.error(errorKey(error));
    const marker = markerOfError(error);

    return marker ? `${text} (${marker})` : text;
  }
}
