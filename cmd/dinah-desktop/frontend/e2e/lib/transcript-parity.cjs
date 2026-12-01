// This function is self-contained so Playwright can evaluate it in the page.
function transcriptParity(root, options) {
  if (!root) throw new Error('The transcript owner is missing.');
  const originalIDs = new Set();
  for (const element of [root, ...root.querySelectorAll('*')]) {
    if (!element.id) continue;
    if (originalIDs.has(element.id)) throw new Error('The transcript contains a duplicate element ID.');
    originalIDs.add(element.id);
  }
  const names = new Map();
  function name(id) {
    if (!names.has(id)) names.set(id, 'parity-id-' + names.size);
    return names.get(id);
  }
  function reference(id) {
    if (!originalIDs.has(id)) throw new Error('A transcript reference has no target inside its owner.');
    return name(id);
  }
  const lists = new Set(['aria-controls', 'aria-labelledby', 'aria-describedby', 'aria-owns', 'aria-flowto', 'headers']);
  const singles = new Set(['for', 'list', 'form', 'aria-activedescendant', 'aria-details', 'aria-errormessage']);
  const copy = root.cloneNode(true);
  const startupPictures = new Set(options && options.startupVisibleImageIndexes || []);
  const pictureIndexes = new Map(Array.from(copy.querySelectorAll('img')).map((image, index) => [image, index]));
  for (const element of [copy, ...copy.querySelectorAll('*')]) {
    // Attribute order has no meaning. Node order and reference targets do.
    const attributes = Array.from(element.attributes).sort((a, b) => a.name.localeCompare(b.name));
    for (const attribute of attributes) element.removeAttribute(attribute.name);
    for (const attribute of attributes) {
      let value = attribute.value;
      if (attribute.name === 'id') value = name(value);
      else if (attribute.name === 'loading' && element.tagName === 'IMG' && startupPictures.has(pictureIndexes.get(element)) && ['lazy', 'eager'].includes(value)) value = 'startup-visible';
      else if (lists.has(attribute.name)) value = value.trim().split(/\s+/).filter(Boolean).map(reference).join(' ');
      else if (singles.has(attribute.name) && value) value = reference(value);
      else if ((attribute.name === 'href' || attribute.name === 'xlink:href') && value.startsWith('#') && value.length > 1) value = '#' + reference(value.slice(1));
      value = value.replace(/url\(\s*(['"]?)#([^\s)'"]+)\1\s*\)/g, (_, quote, id) => 'url(#' + reference(id) + ')');
      element.setAttribute(attribute.name, value);
    }
  }
  return {
    rows: Array.from(copy.querySelectorAll('.activity-row')).map(row => row.outerHTML),
    images: Array.from(root.querySelectorAll('img')).map(image => ({ source: image.getAttribute('src'), alt: image.alt, complete: image.complete, width: image.naturalWidth, height: image.naturalHeight }))
  };
}

module.exports = { transcriptParity };
