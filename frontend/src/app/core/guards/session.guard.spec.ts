import { routeWithoutQuery } from './session.guard';

/**
 * The guard compares the route, not the full URL.
 *
 * **QA-01 regression:** with `?ai=required`, comparing `state.url` against `/settings` made the
 * redirect repeat endlessly and the application never finished loading.
 */
describe('routeWithoutQuery', () => {
  it('removes the query and the fragment', () => {
    expect(routeWithoutQuery('/settings?ai=required')).toBe('/settings');
    expect(routeWithoutQuery('/forbidden?ai=required')).toBe('/forbidden');
    expect(routeWithoutQuery('/tickets/CS-2026-0001?tab=history#top')).toBe(
      '/tickets/CS-2026-0001',
    );
  });

  it('leaves a route without a query intact', () => {
    expect(routeWithoutQuery('/settings')).toBe('/settings');
    expect(routeWithoutQuery('/')).toBe('/');
  });

  it('falls back to the root when the URL is empty', () => {
    expect(routeWithoutQuery('')).toBe('/');
  });
});
