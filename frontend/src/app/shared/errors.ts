import { HttpErrorResponse } from '@angular/common/http';

/**
 * The error key the backend sent.
 *
 * Errors travel **as keys** —`{"error": "users.email.duplicated"}`— and the screen translates them with
 * `TranslationService.error` (`docs/interface-and-experience.md`, section 8). This is the only thing to do
 * first: extract the key from the response.
 *
 * If what arrived is not one of our keys —a network cut, an nginx 502, a `500` with no body— the
 * generic key is returned: **a screen never ends up saying nothing**, and it does not show technical
 * text either.
 */
export function errorKey(error: unknown): string {
  if (error instanceof HttpErrorResponse && typeof error.error?.error === 'string') {
    return error.error.error;
  }

  return 'error interno';
}

/**
 * The marker the backend could not resolve, when the answer names it.
 *
 * The mail editor uses it to say **which** marker is missing or not accepted, instead of a
 * notice that only says that one of them failed.
 */
export function markerOfError(error: unknown): string | null {
  if (error instanceof HttpErrorResponse && typeof error.error?.marker === 'string') {
    return error.error.marker;
  }

  return null;
}

export function memoryOfError(error: unknown): { requiredBytes: number; availableBytes: number } | null {
  if (!(error instanceof HttpErrorResponse)) return null;
  const requiredBytes = error.error?.requiredBytes;
  const availableBytes = error.error?.availableBytes;
  if (typeof requiredBytes !== 'number' || requiredBytes < 0 ||
      typeof availableBytes !== 'number' || availableBytes < 0) return null;
  return { requiredBytes, availableBytes };
}
