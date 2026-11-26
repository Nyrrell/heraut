// portal moves an element to the end of <body>: fixed overlays (menus,
// dialogs) must not be placed relative to a transformed ancestor, such as
// the sidebar while it is swiped.
export function portal(node: HTMLElement) {
  document.body.appendChild(node);
  return {
    destroy() {
      node.remove();
    },
  };
}
