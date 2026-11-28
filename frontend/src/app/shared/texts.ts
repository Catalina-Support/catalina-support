/**
 * Fill a template with its data: `{nombre}` is replaced by what is passed in.
 *
 * It lives in `shared` and not in a module because **two modules use it**: tickets (inbox notices,
 * removing a tag, creation) and users (the confirmation of sending the link). One module does not
 * import from another —it is the hard modularity rule— so what is shared goes here.
 *
 * If a key is missing from the data, it is left **empty** rather than `undefined`: a screen must not show
 * the word "undefined" because of a missing gap.
 */
/**
 * The text placeholders remain in Spanish because they are part of the translation
 * (`{quien}`, `{estado}`…), and the code that fills them speaks English. This table joins them: the text
 * asks for `{quien}` and the object brings `who`.
 */
const PLACEHOLDER_TO_ENGLISH: Record<string, string> = {
  quien: 'who', estado: 'state', etiqueta: 'label', numero: 'number', detalle: 'detail',
  correo: 'email', nombre: 'name', cantidad: 'quantity', desde: 'from', hasta: 'until',
  desfase: 'offset', destinatario: 'recipient', disco: 'disk', disponible: 'available',
  hora: 'hour', instalacion: 'installation', marcadores: 'markers', modelo: 'model',
  paso: 'step', ram: 'ram', requerida: 'required', saludo: 'greeting', actor: 'actor',
  aceleracion: 'acceleration', n: 'n', total: 'total',
};

export function interpolate(template: string, data: Record<string, string>): string {
  return template.replace(/\{(\w+)\}/g, (_, key: string) => {
    const english = PLACEHOLDER_TO_ENGLISH[key];
    return data[key] ?? (english ? data[english] : undefined) ?? '';
  });
}

/**
 * The readable text of a rich body, without tags or scripts.
 *
 * The inbox quick view shows the last comment as plain text: it does not need the full editor or
 * attachments, and this way no one's HTML is painted outside the record. `DOMParser` does not execute
 * scripts; only `textContent` is read.
 */
export function textPlainOfHtml(html: string): string {
  if (!html) {
    return '';
  }

  const document = new DOMParser().parseFromString(html, 'text/html');
  return (document.body.textContent ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}
