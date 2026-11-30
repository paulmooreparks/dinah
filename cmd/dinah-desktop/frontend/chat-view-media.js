/* Decoded pixels survive a closed view without retaining image elements. */
(function () {
  'use strict';
  function capture(root, shell) {
    var backings = [], copies = shell.querySelectorAll('img');
    shell.querySelectorAll('.retained-image-cover').forEach(function (canvas) { canvas.remove(); });
    root.querySelectorAll('img').forEach(function (image, index) {
      var pixels = image._retainedPixels;
      if (!pixels && image.complete && image.naturalWidth && image.naturalHeight) {
        var canvas = document.createElement('canvas'); canvas.width = image.naturalWidth; canvas.height = image.naturalHeight;
        var context = canvas.getContext('2d'); context.drawImage(image, 0, 0);
        pixels = context.getImageData(0, 0, canvas.width, canvas.height); canvas.width = canvas.height = 0;
      }
      if (!pixels) return;
      backings.push({ source: image.currentSrc || image.src, pixels: pixels });
      if (copies[index]) {
        if (!copies[index].hasAttribute('width')) copies[index].setAttribute('width', pixels.width);
        if (!copies[index].hasAttribute('height')) copies[index].setAttribute('height', pixels.height);
        if (image._retainedOpacity != null) copies[index].style.opacity = image._retainedOpacity;
      }
    });
    return backings;
  }
  function prepare(root, backings) {
    root.querySelectorAll('img').forEach(function (image) {
      var backing = (backings || []).find(function (entry) { return entry.source === image.src; });
      if (!backing) return;
      var canvas = document.createElement('canvas'); canvas.className = 'retained-image-cover';
      canvas.width = backing.pixels.width; canvas.height = backing.pixels.height;
      canvas.setAttribute('aria-hidden', 'true');
      canvas.style.cssText = 'position:absolute;left:0;top:0;width:100%;height:100%;pointer-events:none';
      canvas.getContext('2d').putImageData(backing.pixels, 0, 0);
      var frame = image.parentElement;
      if (!frame.classList.contains('media-image-frame')) { frame = document.createElement('span'); frame.className = 'media-frame media-image-frame'; image.replaceWith(frame); frame.appendChild(image); }
      frame.insertBefore(canvas, image);
      image._retainedOpacity = image.style.opacity; image.style.opacity = '0';
      image._retainedPixels = backing.pixels; image._retainedCover = canvas;
    });
  }
  function adopt(root) {
    root.querySelectorAll('img').forEach(function (image) {
      var cover = image._retainedCover;
      if (!cover) return;
      image.decode().then(function () {
        image.style.opacity = image._retainedOpacity; cover.remove();
        image._retainedPixels = null; image._retainedCover = null;
      }, function () { /* The retained pixels remain visible when a replacement cannot decode. */ });
    });
  }
  function detach(root) {
    root.querySelectorAll('img, .retained-image-cover').forEach(function (element) { element.remove(); });
  }
  window.dinahChatViewMedia = { capture: capture, prepare: prepare, adopt: adopt, detach: detach };
})();
