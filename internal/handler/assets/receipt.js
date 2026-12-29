// Shared by the hosted form and the Shadow DOM widget. Never interpolate
// operator text into HTML, expose booking data to a URL, or load a remote mark.
function addReceipt(card, panel, booking, slot, eventName, zone, back) {
  if (!card || !panel || !booking || !slot || booking.status !== 'confirmed' ||
      booking.payment_required || booking.checkout_url || booking.cancelled ||
      (booking.payment_status !== undefined && booking.payment_status !== 'none') ||
      typeof booking.id !== 'string' || !/^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/.test(booking.id) ||
      !panel.event_id || panel.event_id !== booking.event_type_id ||
      Date.parse(booking.start_at) !== Date.parse(slot.start) ||
      Date.parse(booking.end_at) !== Date.parse(slot.end) ||
      !(Date.parse(booking.end_at) > Date.parse(booking.start_at))) return;
  const text = (s, max) => typeof s === 'string' && s.trim() && s.length <= max;
  if (!text(panel.quote, 560) || !text(panel.attribution, 280) || !text(panel.ranking, 320) ||
      !text(panel.clients, 128) || !text(panel.back, 128) || !text(panel.confirmed, 128) ||
      !/^[a-z]{2,3}$/.test(panel.lang) || !/^[a-z]{2,3}$/.test(panel.quote_lang) ||
      !Array.isArray(panel.marks) || panel.marks.length < 3 || panel.marks.length > 5 ||
      !panel.marks.every(mark => mark && text(mark.name, 160) && text(mark.png, 88000) &&
        /^iVBORw0KGgo[A-Za-z0-9+/]+=*$/.test(mark.png))) return;
  const view = card.querySelector('.confirm-view');
  if (!view || view.querySelector('.receipt-proof')) return;
  function node(tag, name, content) {
    const n = document.createElement(tag);
    n.className = name;
    if (content) n.textContent = content;
    return n;
  }
  const proof = node('section', 'receipt-proof');
  proof.lang = panel.lang;
  const quote = node('blockquote', 'receipt-quote', '“' + panel.quote + '”');
  quote.lang = panel.quote_lang;
  const marks = node('div', 'receipt-marks');
  for (const mark of panel.marks) {
    const logo = node('img', 'receipt-logo');
    logo.alt = mark.name;
    logo.src = 'data:image/png;base64,' + mark.png;
    marks.appendChild(logo);
  }
  proof.append(quote, node('p', 'receipt-attribution', panel.attribution),
    node('p', 'receipt-ranking', panel.ranking), node('p', 'receipt-clients', panel.clients), marks);

  const heading = view.querySelector('h3');
  const original = heading.textContent;
  const names = Array.isArray(booking.hosts) ? booking.hosts.filter(h => h && text(h.name, 160)).map(h => h.name) : [];
  const info = node('p', 'receipt-event', [eventName, names.join(', '), zone].filter(Boolean).join(' · '));
  const action = node('button', 'receipt-back', panel.back);
  action.type = 'button';
  action.lang = panel.lang;
  function clear() {
    card.classList.remove('receipt-open');
    proof.remove();
    info.remove();
    action.remove();
    heading.textContent = original;
    heading.removeAttribute('tabindex');
    heading.removeAttribute('lang');
  }
  action.addEventListener('click', () => { clear(); back(); });
  heading.textContent = panel.confirmed;
  heading.lang = panel.lang;
  heading.tabIndex = -1;
  view.querySelector('.when').after(info);
  view.append(action, proof);
  card.classList.add('receipt-open');
  heading.focus({preventScroll: true});
  const top = heading.getBoundingClientRect().top;
  if (top < 0 || top > window.innerHeight / 2) card.scrollIntoView({block: 'start', behavior: 'instant'});
  return clear;
}
