import {
  MENTION_ATTRIBUTE,
  MISSING_CLASS,
  addressAllowed,
  isImage,
  isVideo,
  extensionAllowed,
  htmlSavable,
  suggestionsPlacement,
  mentionWritten,
  textAsHtml,
} from './editor-with-attachments';

/**
 * What the editor **produces for saving**, which is the part most easily broken in all of this: the text
 * sent must carry attachment references by name and **no address**, and only the attributes from the
 * backend whitelist (`docs/modules/tickets.md`, section 2.3). If the preview's `blob:` or a class slips
 * through, the backend rejects the whole comment with `tickets.body.notAllowed`.
 *
 * It is tested on real nodes, with the HTML mounted in a container: it is exactly what is in the canvas
 * when someone writes.
 */
function savable(html: string): string {
  const container = document.createElement('div');
  container.innerHTML = html;

  return htmlSavable(container);
}

describe('The accepted extensions', () => {
  it('accepts the four video ones, which were added on 2026-09-26', () => {
    expect(['x.mp4', 'x.webm', 'x.mov', 'x.avi'].every(extensionAllowed)).toBe(true);
  });

  it('accepts the usual: images, PDF, Office, text, and archives', () => {
    const allowed = [
      'a.png',
      'a.jpg',
      'a.jpeg',
      'a.gif',
      'a.webp',
      'a.pdf',
      'a.docx',
      'a.xlsx',
      'a.txt',
      'a.zip',
    ];

    expect(allowed.every(extensionAllowed)).toBe(true);
  });

  it('accepts text and code, which were added on 2026-09-26', () => {
    // This is what is sent when the case is a query that fails or a deployment that does not start
    // (decision 54). **They are never painted**: they are downloaded.
    const allowed = [
      'consulta.sql',
      'datos.json',
      'config.xml',
      'docker-compose.yml',
      'parametros.yaml',
      'php.ini',
      'nginx.conf',
      'despliegue.sh',
      'script.py',
      'app.js',
      'app.ts',
      'Consulta.java',
      '.htaccess',
      'copia.bak',
      'registro.log',
      'paquete.tar',
      'paquete.gz',
      'paquete.7z',
    ];

    expect(allowed.every(extensionAllowed)).toBe(true);
  });

  it('what is not accepted remains unaccepted', () => {
    expect(extensionAllowed('dibujo.svg')).toBe(false);
    expect(extensionAllowed('instalador.exe')).toBe(false);
    expect(extensionAllowed('pagina.html')).toBe(false);
    expect(extensionAllowed('sin-extension')).toBe(false);
  });

  it('recognizes what is shown inline', () => {
    expect(isImage('captura.PNG')).toBe(true);
    expect(isImage('informe.pdf')).toBe(false);
    expect(isVideo('grabacion.mov')).toBe(true);
    expect(isVideo('captura.png')).toBe(false);
  });
});

describe('Link addresses', () => {
  it('accepts http, https, and mailto', () => {
    expect(addressAllowed('https://ejemplo.com')).toBe(true);
    expect(addressAllowed('http://ejemplo.com')).toBe(true);
    expect(addressAllowed('mailto:soporte@ejemplo.com')).toBe(true);
  });

  it('does not accept anything that executes code or provisional addresses', () => {
    expect(addressAllowed('javascript:alert(1)')).toBe(false);
    expect(addressAllowed('data:text/html,<b>hola</b>')).toBe(false);
    expect(addressAllowed('blob:http://localhost/1234')).toBe(false);
    expect(addressAllowed('')).toBe(false);
  });
});

describe('The HTML that is saved', () => {
  it('keeps the image with its reference and removes its address and class', () => {
    const saved = savable(
      '<p>Mira:</p><img data-adjunto="captura.png" src="blob:http://localhost/1234" class="max-w-full rounded-md border border-borde" alt="captura.png">',
    );

    expect(saved).toBe('<p>Mira:</p><img data-adjunto="captura.png">');
  });

  it('keeps the video with its reference, without `src` and **without `controls`**', () => {
    // `controls` is set by the screen when painting: the attribute is not in the backend whitelist.
    const saved = savable(
      '<video data-adjunto="grabacion.mp4" src="blob:http://localhost/5678" controls class="max-w-full"></video>',
    );

    expect(saved).toBe('<video data-adjunto="grabacion.mp4"></video>');
  });

  it('keeps an attachment link by its name', () => {
    const saved = savable(
      '<a data-adjunto="informe.pdf" href="blob:http://localhost/9999" class="text-primario underline">informe.pdf</a>',
    );

    expect(saved).toBe('<a data-adjunto="informe.pdf">informe.pdf</a>');
  });

  it('keeps a real link, and keeps its text if the address is invalid', () => {
    expect(savable('<a href="https://ejemplo.com">Ejemplo</a>')).toBe(
      '<a href="https://ejemplo.com">Ejemplo</a>',
    );
    expect(savable('<a href="javascript:alert(1)">Pincha</a>')).toBe('Pincha');
  });

  it('lets through neither style, nor class, nor any attribute starting with `on`', () => {
    const saved = savable('<p class="cuerpo" style="color: red" onclick="alert(1)">Hola</p>');

    expect(saved).toBe('<p>Hola</p>');
  });

  it('drops a `<script>` with what it contains, not just the tag', () => {
    expect(savable('<p>Hola</p><script>alert(1)</script>')).toBe('<p>Hola</p>');
  });

  it('unwraps what is not on the list: the text stays and the tag goes', () => {
    expect(savable('<span>Hola</span>')).toBe('Hola');
    expect(savable('<font color="red">Hola</font>')).toBe('Hola');
  });

  it('saves formatting with the whitelist names', () => {
    expect(savable('<b>Negrita</b><i>Cursiva</i><strike>Tachado</strike>')).toBe(
      '<strong>Negrita</strong><em>Cursiva</em><s>Tachado</s>',
    );
    expect(savable('<div>Uno</div><div>Dos</div>')).toBe('<p>Uno</p><p>Dos</p>');
    expect(savable('<ul><li>Uno</li></ul><ol><li>Dos</li></ol><br>')).toBe(
      '<ul><li>Uno</li></ul><ol><li>Dos</li></ol><br>',
    );
  });

  it('escapes what HTML would swallow', () => {
    expect(savable('a < b & c')).toBe('a &lt; b &amp; c');
  });

  it('does not save the marker of an attachment that did not upload: it belongs to the screen, not the text', () => {
    expect(
      savable(`<p>Hola</p><span class="${MISSING_CLASS}">No subió: x.png</span>`),
    ).toBe('<p>Hola</p>');
  });
});

describe('Pasting text', () => {
  it('respects line breaks and escapes tags', () => {
    expect(textAsHtml('Uno\nDos <tres> & cuatro')).toBe('Uno<br>Dos &lt;tres&gt; &amp; cuatro');
  });
});

/* --------------------------------------------------------------------------------------------
 * The backend whitelist, checked against what comes out of the editor
 * ------------------------------------------------------------------------------------------ */

/** The tags the backend sanitiser accepts. **None other**. */
const LABELS = [
  'p',
  'br',
  'strong',
  'b',
  'em',
  'i',
  'u',
  's',
  'strike',
  'ul',
  'ol',
  'li',
  'a',
  'img',
  'video',
];

/** And the attributes it accepts, per tag: `img` and `video` only their reference, and `a` one of the two. */
function atributosAllowed(label: string, attribute: string, value: string): boolean {
  if (label === 'img' || label === 'video') {
    return attribute === 'data-adjunto' && value.trim() !== '';
  }

  if (label === 'a') {
    if (attribute === 'data-adjunto') {
      return value.trim() !== '';
    }

    return (
      attribute === 'href' &&
      (value.startsWith('http://') || value.startsWith('https://') || value.startsWith('mailto:'))
    );
  }

  return false;
}

/**
 * A canvas text with everything that could slip through, to check that what comes out passes the backend
 * gate: it mirrors the rules of `backend/modules/tickets/services/body.go`, and is here because **a
 * preview `class` would make the whole comment be rejected** with `tickets.body.notAllowed`.
 */
const CANVAS_SUCIO = [
  '<p class="cuerpo" style="color: red" onclick="alert(1)">Hola</p>',
  '<div>Un renglón</div>',
  '<span>Sin etiqueta</span><font color="red">Vieja</font>',
  '<b>Negrita</b><i>Cursiva</i><strike>Tachado</strike><u>Subrayado</u>',
  '<ul><li>Uno</li></ul><ol><li>Dos</li></ol><br>',
  '<img data-adjunto="captura.png" src="blob:https://ejemplo/1" class="max-w-full rounded-md border" alt="captura.png">',
  '<img src="https://fuera.example/contador.gif" onerror="alert(1)">',
  '<video data-adjunto="grabacion.mp4" src="blob:https://ejemplo/2" controls class="max-w-full"></video>',
  '<video src="blob:https://ejemplo/3"></video>',
  '<a data-adjunto="informe.pdf" href="blob:https://ejemplo/4" class="text-primario underline">informe.pdf</a>',
  '<a href="https://ejemplo.com">Un enlace</a>',
  '<a href="javascript:alert(1)">Malo</a>',
  '<a>Sin dirección ni adjunto</a>',
  '<script>alert(1)</script>',
  '<iframe src="https://fuera.example"></iframe>',
  '<img data-adjunto="captura.png">',
].join('');

describe('What comes out of the editor passes the backend whitelist', () => {
  const saved = savable(CANVAS_SUCIO);
  const container = document.createElement('div');
  container.innerHTML = saved;

  it('leaves no tag that is not on the list', () => {
    const labels = Array.from(container.querySelectorAll('*')).map((nodo) =>
      nodo.tagName.toLowerCase(),
    );

    expect(labels.filter((label) => !LABELS.includes(label))).toEqual([]);
  });

  it('leaves no attribute that the backend does not accept, not one', () => {
    const sobran: string[] = [];

    for (const elemento of Array.from(container.querySelectorAll('*'))) {
      const label = elemento.tagName.toLowerCase();

      for (const attribute of Array.from(elemento.attributes)) {
        if (!atributosAllowed(label, attribute.name, attribute.value)) {
          sobran.push(`${label}[${attribute.name}="${attribute.value}"]`);
        }
      }
    }

    expect(sobran, 'un atributo de más rechaza el comentario entero').toEqual([]);
  });

  it('keeps the image, video, and PDF with their reference, and without addresses', () => {
    expect(saved).toContain('<img data-adjunto="captura.png">');
    expect(saved).toContain('<video data-adjunto="grabacion.mp4"></video>');
    expect(saved).toContain('<a data-adjunto="informe.pdf">informe.pdf</a>');
    expect(saved).not.toContain('blob:');
    expect(saved).not.toContain('src=');
  });

  it('emits no image, video, or link without what the backend requires', () => {
    // Without `data-adjunto`, images and video **do not come out**; and a link with no valid address keeps
    // its text, which is what was written, and loses the tag.
    expect(saved).not.toContain('fuera.example');
    expect(saved).not.toContain('javascript:');
    expect(saved).toContain('Malo');
    expect(saved).toContain('Sin dirección ni adjunto');
    expect(saved).toContain('<a href="https://ejemplo.com">Un enlace</a>');

    const enlacesEmpty = Array.from(container.querySelectorAll('a')).filter(
      (link) => !link.hasAttribute('href') && !link.hasAttribute('data-adjunto'),
    );

    expect(enlacesEmpty).toEqual([]);
  });

  it('keeps formatting and line breaks, which is what it does accept', () => {
    expect(saved).toContain('<p>Hola</p>');
    expect(saved).toContain('<p>Un renglón</p>');
    expect(saved).toContain(
      '<strong>Negrita</strong><em>Cursiva</em><s>Tachado</s><u>Subrayado</u>',
    );
    expect(saved).toContain('<ul><li>Uno</li></ul><ol><li>Dos</li></ol><br>');
    expect(saved).toContain('Sin etiqueta');
    expect(saved).toContain('Vieja');
  });
});

describe('mentions inside the text', () => {
  // The mention is saved **by identifier, not by name** (docs/modules/tickets.md, decision 58):
  // the name is read, but the datum is the identifier, and this is what keeps a surname change from
  // breaking the ticket watch.
  const inTOContainer = (html: string): HTMLElement => {
    const container = document.createElement('div');
    container.innerHTML = html;

    return container;
  };

  it('the person identifier is kept, and so is the name that is read', () => {
    const container = inTOContainer(
      `<p>Mira esto, <span ${MENTION_ATTRIBUTE}="12">María Pérez</span></p>`,
    );

    expect(htmlSavable(container)).toBe(
      `<p>Mira esto, <span ${MENTION_ATTRIBUTE}="12">María Pérez</span></p>`,
    );
  });

  it('classes and anything extra that is pasted are dropped, and the name stays', () => {
    // This is the case of copying a comment from another screen: it arrives with `class`, `style` and even
    // an unrelated `data-` attribute. None of that is in the whitelist, so it goes; the name stays.
    const container = inTOContainer(
      `<span ${MENTION_ATTRIBUTE}="12" class="text-primario" style="color:red">María</span>`,
    );

    expect(htmlSavable(container)).toBe(`<span ${MENTION_ATTRIBUTE}="12">María</span>`);
  });

  it('a mention without an identifier, or with one that is not, is unwrapped', () => {
    // The backend would reject it whole (`tickets.body.notAllowed`), so the tag is removed here and
    // the text stays: it is what is done with any tag not in the list.
    expect(htmlSavable(inTOContainer('<span>María</span>'))).toBe('María');
    expect(
      htmlSavable(inTOContainer(`<span ${MENTION_ATTRIBUTE}="abc">María</span>`)),
    ).toBe('María');
    expect(htmlSavable(inTOContainer(`<span ${MENTION_ATTRIBUTE}="0">María</span>`))).toBe(
      'María',
    );
  });
});

describe('the mention written with an at sign', () => {
  // It is the rule that decides when the mention list appears while typing
  // (docs/interface-and-experience.md, decision 74).
  it('with a half-typed at sign, returns what has been written', () => {
    expect(mentionWritten('Por favor @sop')).toBe('sop');
    expect(mentionWritten('Por favor @')).toBe('');
    expect(mentionWritten('@soporte2@demo.com')).toBe('soporte2@demo.com');
  });

  it('without an at sign, or with the mention already finished, there is nothing half-typed', () => {
    expect(mentionWritten('Por favor, míralo')).toBeNull();
    expect(mentionWritten('Por favor @soporte2 ayúdame')).toBeNull();
    expect(mentionWritten('')).toBeNull();
  });

  it('the whole email works as a search, and consecutive at signs find no one', () => {
    // The full email, which is how the owner writes it: the mention at-sign and the email at-sign.
    expect(mentionWritten('@soporte2@demo.com')).toBe('soporte2@demo.com');
    expect(mentionWritten('Por favor @soporte2@demo.com')).toBe('soporte2@demo.com');

    // Two at-signs in a row: the search is the second one, and it finds nobody (the list does not appear).
    expect(mentionWritten('@@')).toBe('@');
  });
});

describe('where the list of people to tag is placed', () => {
  // What was requested on 2026-09-29 (decision 89): **next to the cursor**, not above the comment block.
  const window = { width: 1200, height: 800 };
  const cursor = { left: 300, top: 400, below: 420 };

  it('below the cursor, when it fits', () => {
    const site = suggestionsPlacement(cursor, 200, window);

    expect(site.top).toBe(424);
    expect(site.left).toBe(300);
    expect(site.maxHeight).toBe(200);
  });

  it('above, when it does not fit below', () => {
    const below = { left: 300, top: 700, below: 720 };
    const site = suggestionsPlacement(below, 200, window);

    expect(site.top).toBe(496);
  });

  it('and it never goes off the right edge', () => {
    const toTheRight = { left: 1150, top: 400, below: 420 };
    const site = suggestionsPlacement(toTheRight, 200, window);

    expect(site.left).toBe(1200 - 320 - 8);
  });
});
