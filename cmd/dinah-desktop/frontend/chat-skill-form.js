/* Each chat owns a skill form and assembles its command with skill-inputs. */
(function () {
  'use strict';

  function build($, viewPrefix, skill, values) {
    var specs = dinahSkillInputs.parse(skill.hint);
    if (!specs.length) return null;
    var form = { skill: skill, fields: [], words: null };
    $('skill-form-name').textContent = '/' + skill.name;
    $('skill-form-desc').textContent = (skill.description || '').trim();
    $('skill-form-desc').title = (skill.description || '').trim();
    var host = $('skill-form-fields'); host.replaceChildren();
    specs.forEach(function (spec, n) {
      if (spec.kind === 'words') {
        form.words = spec;
        $('prompt').placeholder = spec.label.charAt(0).toUpperCase() + spec.label.slice(1) + (spec.required ? '' : ' (optional)');
        return;
      }
      var field = dinahSkillInputs.field(spec, viewPrefix + '-skill-field-' + n);
      if (spec.kind === 'text' && /title|name/i.test(spec.label)) field.wrap.classList.add('wide');
      if (spec.kind === 'text') field.el.placeholder = spec.label;
      var value = values && values[form.fields.length];
      if (value) {
        field.el.value = value.value; field.el.checked = value.checked;
        field.wrap.classList.toggle('missing', !!value.missing);
        if (value.start != null && field.el.setSelectionRange) field.el.setSelectionRange(value.start, value.end, value.direction);
      }
      host.appendChild(field.wrap); form.fields.push(field);
    });
    $('skill-form').hidden = false;
    $('skill-form-preview').textContent = dinahSkillInputs.assemble(skill.name, form.fields, $('prompt').value, form.words, false, true);
    return form;
  }

  function create(adapter) {
    const { element: $, viewPrefix, typed, send } = adapter;

    /* ---- A skill's parameters as a form ----------------------------------
       A skill's argument-hint (Devin's documented front-matter field) is read
       as the usual convention: <required>, [optional], quotes round a value
       with spaces, a|b for a choice, --flag and --flag <value>. Each
       parameter becomes a field. A last parameter written as words ("the
       change, in your words") is the prompt box itself. Send puts the command
       together; Esc or the cross goes back to typing it by hand. */
    var form = null;      // { skill, fields: [{ spec, el }], words }
    function openForm(skill, options) {
      form = build($, viewPrefix, skill, options && options.values);
      if (!form) return false;
      form.fields.forEach(function (field) {
        field.el.addEventListener('input', function () { field.wrap.classList.remove('missing'); preview(); });
        field.el.addEventListener('change', preview);
      });
      $('skill-form').hidden = false;
      typed();
      preview();
      var first = form.fields.filter(function (f) { return !f.el.value; })[0];
      if (!options || options.focus !== false) (first ? first.el : $('prompt')).focus();
      return true;
    }

    // The command the form stands for, or null with the missing fields marked.
    // With partial set, the command so far, complete or not.
    function assemble(mark, partial) {
      return dinahSkillInputs.assemble(form.skill.name, form.fields, $('prompt').value, form.words, mark, partial);
    }
    function preview() { if (form) $('skill-form-preview').textContent = assemble(false, true); }
    $('prompt').addEventListener('input', preview);

    function closeForm(keep) {
      if (!form) return;
      var cmd = keep ? assemble(false, true) : null;
      form = null;
      $('skill-form').hidden = true;
      adapter.refreshWorking();
      if (cmd) { $('prompt').value = cmd + ' '; typed(); }
      $('prompt').focus();
    }
    $('skill-form-close').addEventListener('click', function () { closeForm(true); });
    $('skill-form').addEventListener('keydown', function (e) {
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeForm(true); }
      else if (e.key === 'Enter' && e.target.tagName !== 'SELECT') { e.preventDefault(); send('auto'); }
    });

    function clear() { form = null; $('skill-form').hidden = true; }
    return { openForm, closeForm, assemble, clear, isOpen: () => !!form, skill: () => form && form.skill,
      snapshot: () => form && { skill: structuredClone(form.skill), fields: form.fields.map(field => ({ value: field.el.value, checked: field.el.checked,
        missing: field.wrap.classList.contains('missing'), start: field.el.selectionStart, end: field.el.selectionEnd, direction: field.el.selectionDirection })) },
      restore: value => { if (value) openForm(value.skill, { values: value.fields, focus: false }); else clear(); }
    };
  }

  window.dinahChatSkillForm = { create, prepare: ($, prefix, value) => { if (value) build($, prefix, value.skill, value.fields); } };
})();
