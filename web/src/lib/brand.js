// Product names shown in the UI: the only place to change them.
export const BRAND = 'xPanel';
export const ADMIN_BRAND = 'xPanel WHM'; // the server administration panel (owner's choice, see CLAUDE.md)
export const ADMIN_SUFFIX = 'WHM'; // drawn after the logo in that panel
let company = ''; // set on the Customization page, shown in the hosting panel and webmail
export const setCompany = (name) => (company = name || '');
export const brandOf = (realm) => (realm === 'admin' ? ADMIN_BRAND : realm === 'webmail' ? (company || BRAND) + ' Webmail' : company || BRAND);
