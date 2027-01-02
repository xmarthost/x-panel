// Product names shown in the UI: the only place to change them.
export const BRAND = 'xPanel';
export const ADMIN_BRAND = 'XHM'; // the server administration panel; its logo is drawn in Logo.svelte
let company = ''; // set on the Customization page, shown in the hosting panel and webmail
export const setCompany = (name) => (company = name || '');
export const brandOf = (realm) => (realm === 'admin' ? ADMIN_BRAND : realm === 'webmail' ? (company || BRAND) + ' Webmail' : company || BRAND);
