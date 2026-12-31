import { LitElement, html, css } from 'lit';

await Promise.reject(new Error('tla-reject-boom'));

class TlaReject extends LitElement {
  static styles = css`:host { display: block; }`;
  render() { return html`<p>never</p>`; }
}
customElements.define('tla-reject', TlaReject);
