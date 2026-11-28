import { HttpErrorResponse } from '@angular/common/http';

import { memoryOfError } from './errors';

describe('memoryOfError', () => {
  it('keeps the structured figures of a memory rejection', () => {
    const error = new HttpErrorResponse({
      status: 422,
      error: { requiredBytes: 6 * 1024 ** 3, availableBytes: 5 * 1024 ** 3 },
    });

    expect(memoryOfError(error)).toEqual({
      requiredBytes: 6 * 1024 ** 3,
      availableBytes: 5 * 1024 ** 3,
    });
  });

  it('rejects incomplete or invalid figures', () => {
    expect(memoryOfError(new HttpErrorResponse({ error: { requiredBytes: -1 } }))).toBeNull();
    expect(memoryOfError(new Error('sin respuesta HTTP'))).toBeNull();
  });
});
