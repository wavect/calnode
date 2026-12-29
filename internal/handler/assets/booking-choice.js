// Shared by the hosted form and both widgets. A missing field is not an
// unanswered question. Never derive a choice from a default or a hidden radio.
function visibleChoice(field, offer, phone) {
  if (!field || !offer || phone || field.disabled || field.hidden || !field.isConnected ||
      !field.getClientRects().length || getComputedStyle(field).visibility !== 'visible' ||
      (field.checkVisibility && !field.checkVisibility({opacityProperty: true, visibilityProperty: true}))) return;
  const selected = field.querySelector('input:checked');
  if (selected && !['yes','no'].includes(selected.value)) return;
  const decision = {notice_version: offer.notice_version, lang: offer.lang,
    accepted: selected ? selected.value === 'yes' : null};
  if (offer.presentation_token) decision.presentation_token = offer.presentation_token;
  else if (!selected) return;
  return decision;
}

// Cache one pending submission in memory only. An uncertain retry reuses
// the exact bytes and idempotency key. A second booking gets a fresh token.
function bookingRequest(base, offer) {
  let pending;
  return async function (payload, current) {
    const headers = {'Content-Type': 'application/json'};
    const original = JSON.stringify(payload);
    if (!payload.booking_consent?.presentation_token) return {method:'POST', headers, body:original};
    if (pending && pending.original === original && current()) return pending.request;
    const url = base + '/v1/event-types/' + encodeURIComponent(payload.event_type_slug) +
      '/public?lang=' + encodeURIComponent(offer.lang);
    const response = await fetch(url, {cache:'no-store', redirect:'error', referrerPolicy:'no-referrer'});
    if (!response.ok) throw new Error('offer unavailable');
    const info = await response.json();
    const refreshed = info.booking_consent;
    const same = refreshed && info.location_type === 'google_meet' && info.price_cents === 0 &&
      ['lang','notice_version','label','yes_label','no_label','details','privacy_url','privacy_label']
        .every(k => offer[k] === refreshed[k]) && /^[A-Za-z0-9_-]{75}$/.test(refreshed.presentation_token);
    if (!current()) throw new Error('form changed');
    // A changed or withdrawn offer cannot silently convert a yes or no
    // into an unanswered question. Ordinary booking remains available.
    if (!same) {
      delete payload.booking_consent;
      return {method:'POST', headers, body:JSON.stringify(payload)};
    }
    payload.booking_consent.presentation_token = refreshed.presentation_token;
    headers['Idempotency-Key'] = crypto.randomUUID();
    const request = {method:'POST', headers, body:JSON.stringify(payload)};
    pending = {original, request};
    return request;
  };
}
