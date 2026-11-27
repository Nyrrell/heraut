// portal moves an element to the end of <body>: fixed overlays (menus,
// dialogs) must not be placed relative to a transformed ancestor, such as
// the sidebar while it is swiped.
//
// The element must be the only root of its component's markup: Svelte
// removes a block by walking from its first node to its last, so a moved
// boundary node makes it walk on and remove the nodes that follow (the
// <main> beside the sidebar).
export function portal(node: HTMLElement) {
  document.body.appendChild(node);
  return {
    destroy() {
      node.remove();
    },
  };
}
