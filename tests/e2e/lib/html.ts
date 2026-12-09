// Just enough HTML reading to seed through the real forms: no parser dependency.
const decode = (s: string) =>
  s.replace(/&#34;|&quot;/g, '"').replace(/&#39;|&apos;/g, "'").replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&');

function attrs(tag: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const m of tag.matchAll(/([\w:-]+)(?:="([^"]*)")?/g)) out[m[1]] = decode(m[2] ?? '');
  return out;
}

export interface Form {
  fields: Record<string, string>; // name -> default value
  labels: Record<string, string>; // aria-label -> name (accounts, by their name)
}

// formFields reads the inputs and selects of a page the way a browser would submit them.
export function formFields(html: string): Form {
  const fields: Record<string, string> = {};
  const labels: Record<string, string> = {};
  for (const m of html.matchAll(/<input\b([^>]*)>/g)) {
    const a = attrs(m[1]);
    if (!a.name || ['submit', 'button', 'file'].includes(a.type)) continue;
    if (a.type === 'checkbox' && !('checked' in a)) continue;
    fields[a.name] = a.value ?? '';
    if (a['aria-label']) labels[a['aria-label']] = a.name;
  }
  for (const m of html.matchAll(/<select\b([^>]*)>([\s\S]*?)<\/select>/g)) {
    const a = attrs(m[1]);
    if (!a.name || 'disabled' in a) continue;
    const opts = [...m[2].matchAll(/<option\b([^>]*)>([^<]*)/g)].map((o) => ({ ...attrs(o[1]), text: decode(o[2]).trim() }));
    const pick = opts.find((o) => 'selected' in o) ?? opts[0];
    if (pick) fields[a.name] = pick.value ?? pick.text;
  }
  return { fields, labels };
}

// options lists a select's options as text -> value.
export function selectOptions(html: string, name: string): Record<string, string> {
  const m = html.match(new RegExp(`<select\\b[^>]*name="${name}"[^>]*>([\\s\\S]*?)</select>`));
  const out: Record<string, string> = {};
  for (const o of (m?.[1] ?? '').matchAll(/<option\b([^>]*)>([^<]*)/g)) {
    const a = attrs(o[1]);
    out[decode(o[2]).trim()] = a.value ?? decode(o[2]).trim();
  }
  return out;
}
