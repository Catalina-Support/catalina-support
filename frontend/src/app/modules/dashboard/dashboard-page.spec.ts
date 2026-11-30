import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { DashboardPage } from './dashboard-page';
import { DashboardService, type DashboardSummary } from './dashboard.service';

const metric = { value: 0, previous: 0, available: true } as const;
const compliance = { within: 0, outside: 0, percent: 0, available: false, averageActiveMinutes: metric, averageOvertimeMinutes: metric } as const;

function summary(closed: number): DashboardSummary {
  return {
    open: metric,
    openCritical: metric,
    overdue: metric,
    averageFirstResponseMinutes: metric,
    averageResolutionMinutes: metric,
    reopens: metric,
    slaFirstResolution: compliance,
    slaClosure: compliance,
    unanswered: 0,
    returnedToSupport: 0,
    grouping: 'day',
    createdClosed: [{ key: '2026-10-19', value: 3, secondary: closed }],
    byState: [],
    byPriority: [],
    byCategory: [],
    byAssignee: [],
    byRequestType: [],
  };
}

describe('DashboardPage timeline', () => {
  async function mount(closed: number, createdClosed?: DashboardSummary['createdClosed'] | null) {
    await TestBed.configureTestingModule({
      imports: [DashboardPage],
      providers: [
        {
          provide: DashboardService,
          useValue: {
            summary: () =>
              Promise.resolve(
                createdClosed === null
                  ? { ...summary(closed), createdClosed: null as unknown as DashboardSummary['createdClosed'] }
                  : summary(closed),
              ),
            export: () => Promise.resolve(new Blob()),
          },
        },
        { provide: ActivatedRoute, useValue: { snapshot: { queryParamMap: { get: () => null } } } },
        { provide: Router, useValue: { navigate: () => Promise.resolve(true) } },
      ],
    }).compileComponents();
    TestBed.inject(TranslationService).change('en');
    const fixture = TestBed.createComponent(DashboardPage);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    return fixture;
  }

  afterEach(() => TestBed.resetTestingModule());

  it('shows both values without interaction and explains a period with no closures', async () => {
    const fixture = await mount(0);
    const root = fixture.nativeElement as HTMLElement;

    expect(root.querySelector('[aria-label="2026-10-19 · Created: 3"]')?.textContent).toContain(
      '3',
    );
    expect(root.querySelector('[aria-label="2026-10-19 · Closed: 0"]')?.textContent).toContain('0');
    expect(root.textContent).toContain('No tickets closed in this period.');
    expect(root.querySelector('.bg-dashboard-created')).not.toBeNull();
    expect(root.querySelector('.bg-dashboard-closed')).not.toBeNull();
  });

  it('does not show the no-closures explanation when the period contains a closure', async () => {
    const fixture = await mount(2);
    const root = fixture.nativeElement as HTMLElement;

    expect(root.querySelector('[aria-label="2026-10-19 · Closed: 2"]')?.textContent).toContain('2');
    expect(root.textContent).not.toContain('No tickets closed in this period.');
  });

  it('does not fail when the period comes without created/closed rows', async () => {
    const fixture = await mount(0, null);
    const root = fixture.nativeElement as HTMLElement;

    expect(root.textContent).toContain('No tickets closed in this period.');
    expect(root.querySelector('[role="alert"]')).toBeNull();
  });

  it('shows a download icon before the XLSX export label', async () => {
    const fixture = await mount(0);
    const button = Array.from(
      (fixture.nativeElement as HTMLElement).querySelectorAll('button'),
    ).find((candidate) => candidate.textContent?.trim() === 'XLSX');

    expect(button?.querySelector('[data-icono="descargar"]')).not.toBeNull();
  });
});
