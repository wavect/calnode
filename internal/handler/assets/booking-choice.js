// Shared by the hosted form and both widgets. A missing field is not an
// unanswered question. Never derive a choice from a default or a hidden radio.
// A restored checkbox is not a user decision. Remember only an actual
// activation of this control and invalidate it on a silent autofill change.
// This protects the UI, not the identity of the person using it.
function bindCheckbox(field, offer, contact) {
  if (!field || !offer?.notice_version?.endsWith('-v4')) return;
  field.addEventListener('click', event => {
    const box = event.target;
    if (box.type !== 'checkbox' || box !== field.querySelector('input')) return;
    if (!event.isTrusted) {
      field.choiceCleared = true;
      field.choiceMatches = undefined;
      return;
    }
    const selected = box.checked;
    const [name, email] = contact();
    field.choiceCleared = false;
    field.choiceMatches = input => {
      const [currentName, currentEmail] = contact();
      return input === box && input.checked === selected && name === currentName && email === currentEmail;
    };
  });
}

function visibleChoice(field, offer, phone) {
  function visible(element) {
    return element && !element.disabled && !element.hidden && element.isConnected &&
      element.getClientRects().length && getComputedStyle(element).visibility === 'visible' &&
      (!element.checkVisibility || element.checkVisibility({opacityProperty:true, visibilityProperty:true}));
  }
  if (!offer || phone || !visible(field)) return;
  if (offer.notice_version?.endsWith('-v4')) {
    const inputs = field.querySelectorAll('input');
    const box = inputs[0], label = field.querySelector('label'), text = field.querySelector('label span');
    const link = field.querySelector('a');
    if (!visible(label) || !visible(text) || !visible(link) || inputs.length !== 1 ||
        !visible(box) || box.type !== 'checkbox' || box.closest('label') !== label ||
        box.defaultChecked || box.indeterminate || box.required || label.contains(link) ||
        text.textContent !== offer.label || link.textContent !== offer.privacy_label ||
        link.getAttribute('href') !== offer.privacy_url ||
        typeof offer.presentation_token !== 'string' || !/^[A-Za-z0-9_-]{75}$/.test(offer.presentation_token) ||
        (field.choiceMatches ? !field.choiceMatches(box) : box.checked || field.choiceCleared)) return;
    return {notice_version:offer.notice_version, lang:offer.lang, accepted:box.checked ? true : null,
      presentation_token:offer.presentation_token};
  }
  const radios = Array.from(field.querySelectorAll('input[type="radio"]'));
  if (!visible(field.querySelector('legend')) || !visible(field.querySelector('#recording-details')) ||
      !visible(field.querySelector('a')) || radios.length !== 2 ||
      radios.some((radio,i) => radio.value !== ['yes','no'][i] || !visible(radio) || !visible(radio.closest('label')))) return;
  const checked = radios.filter(radio => radio.checked);
  if (checked.length > 1 || (!checked.length && field.choiceCleared)) return;
  const selected = checked[0];
  const decision = {notice_version: offer.notice_version, lang: offer.lang,
    accepted: selected ? selected.value === 'yes' : null};
  if (offer.presentation_token) decision.presentation_token = offer.presentation_token;
  else if (!selected) return;
  return decision;
}

// If identity changes after a choice, an automatic reset is not evidence
// that the new booker deliberately left a displayed offer unanswered.
function resetChoice(field) {
  field.choiceMatches = undefined;
  field.querySelectorAll('input').forEach(radio => {
    if (radio.checked) field.choiceCleared = true;
    radio.checked = false;
  });
}

// Cache one pending submission in memory only, even after an ambiguous
// response or a rate limit. A completed booking gets a new request factory.
function bookingRequest(base, offer) {
  let pending;
  return async function (payload, current) {
    const headers = {'Content-Type': 'application/json'};
    const original = JSON.stringify(payload);
    if (!current()) throw new Error('form changed');
    if (!offer?.presentation_token) return {method:'POST', headers, body:original};
    if (pending && pending.original === original) return pending.request;
    let body = original;
    if (payload.booking_consent?.presentation_token) {
      const url = base + '/v1/event-types/' + encodeURIComponent(payload.event_type_slug) +
        '/public?lang=' + encodeURIComponent(offer.lang);
      let info;
      try {
        const response = await fetch(url, {cache:'no-store', redirect:'error', referrerPolicy:'no-referrer'});
        if (response.ok) info = await response.json();
      } catch (_) { /* A missing offer must not block an ordinary appointment. */ }
      if (!current()) throw new Error('form changed');
      // Another simultaneous submission may have refreshed while we waited.
      if (pending && pending.original === original) return pending.request;
      const refreshed = info?.booking_consent;
      const same = refreshed && info.location_type === 'google_meet' && info.price_cents === 0 &&
        ['lang','notice_version','label','yes_label','no_label','details','privacy_url','privacy_label']
          .every(k => offer[k] === refreshed[k]) && typeof refreshed.presentation_token === 'string' &&
        /^[A-Za-z0-9_-]{75}$/.test(refreshed.presentation_token);
      const booking_consent = same ? {...payload.booking_consent, presentation_token:refreshed.presentation_token} : undefined;
      body = JSON.stringify({...payload, booking_consent});
    }
    headers['Idempotency-Key'] = crypto.randomUUID();
    const request = {method:'POST', headers, body};
    pending = {original, request};
    return request;
  };
}
