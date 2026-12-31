import { LitElement, html, css } from 'lit';

class ThrowEl extends LitElement {
  static styles = css`:host { display: block; }`;
  render() { throw new Error('boom-render'); }
}
customElements.define('throw-el', ThrowEl);
