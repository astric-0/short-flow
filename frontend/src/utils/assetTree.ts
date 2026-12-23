import type { AssetFolderGroup } from '../types';

export interface AssetTreeNode {
  relPath: string;
  segmentName: string;
  group: AssetFolderGroup;
  children: AssetTreeNode[];
  subtreeFileCount: number;
  subtreeOutOfSyncCount: number;
  subtreeFolderCount: number;
  subtreePushKeys: string[];
  subtreePullKeys: string[];
}

export function parentRelPath(relPath: string): string {
  const clean = (relPath || '').replace(/\\+/g, '/').replace(/^\/+|\/+$/g, '');
  const idx = clean.lastIndexOf('/');
  return idx > 0 ? clean.slice(0, idx) : '';
}

export function segmentLabel(relPath: string, fallback = ''): string {
  const clean = (relPath || '').replace(/\\+/g, '/').replace(/^\/+|\/+$/g, '');
  if (!clean) return fallback || 'Root';
  const idx = clean.lastIndexOf('/');
  return idx >= 0 ? clean.slice(idx + 1) : clean;
}

/**
 * Converts a flat sorted slice of AssetFolderGroup entries into a collapsible tree
 * with rolled-up file counts and push/pull keys across nested descendants.
 */
export function buildAssetFolderTree(groups: AssetFolderGroup[]): AssetTreeNode[] {
  const byKey = new Map<string, AssetTreeNode>();
  const ordered: AssetTreeNode[] = [];

  for (const grp of groups) {
    const key = (grp.relPath || '').toLowerCase();
    const node: AssetTreeNode = {
      relPath: grp.relPath,
      segmentName: segmentLabel(grp.relPath, grp.displayName),
      group: grp,
      children: [],
      subtreeFileCount: grp.items?.length ?? 0,
      subtreeOutOfSyncCount: grp.outOfSyncCount ?? 0,
      subtreeFolderCount: 0,
      subtreePushKeys: (grp.items ?? []).filter((i) => i.canUpload).map((i) => i.key),
      subtreePullKeys: (grp.items ?? []).filter((i) => i.canDownload).map((i) => i.key),
    };
    byKey.set(key, node);
    ordered.push(node);
  }

  const roots: AssetTreeNode[] = [];
  for (const node of ordered) {
    let curParent = parentRelPath(node.relPath).toLowerCase();
    let attached = false;
    while (curParent) {
      const parentNode = byKey.get(curParent);
      if (parentNode && parentNode !== node) {
        parentNode.children.push(node);
        attached = true;
        break;
      }
      curParent = parentRelPath(curParent).toLowerCase();
    }
    if (!attached) {
      roots.push(node);
    }
  }

  const rollup = (n: AssetTreeNode) => {
    let files = n.group.items?.length ?? 0;
    let outOfSync = n.group.outOfSyncCount ?? 0;
    let folders = 0;
    const pushKeys = [...n.subtreePushKeys];
    const pullKeys = [...n.subtreePullKeys];

    for (const ch of n.children) {
      rollup(ch);
      files += ch.subtreeFileCount;
      outOfSync += ch.subtreeOutOfSyncCount;
      folders += 1 + ch.subtreeFolderCount;
      pushKeys.push(...ch.subtreePushKeys);
      pullKeys.push(...ch.subtreePullKeys);
    }

    n.subtreeFileCount = files;
    n.subtreeOutOfSyncCount = outOfSync;
    n.subtreeFolderCount = folders;
    n.subtreePushKeys = pushKeys;
    n.subtreePullKeys = pullKeys;
  };

  for (const r of roots) {
    rollup(r);
  }
  return roots;
}
