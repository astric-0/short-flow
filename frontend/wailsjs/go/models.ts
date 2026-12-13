export namespace ai {
	
	export class MetaData {
	    schemaVersion: number;
	    shortId: string;
	    selectedTitleIndex: number;
	    titles: string[];
	    title: string;
	    description: string;
	    tags: string[];
	    pinnedComment: string;
	    analyticsRationale: string;
	    agentId: string;
	    generatedAt: string;
	    clientEdited: boolean;
	    regenerationFeedback: string[];
	
	    static createFrom(source: any = {}) {
	        return new MetaData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schemaVersion = source["schemaVersion"];
	        this.shortId = source["shortId"];
	        this.selectedTitleIndex = source["selectedTitleIndex"];
	        this.titles = source["titles"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.tags = source["tags"];
	        this.pinnedComment = source["pinnedComment"];
	        this.analyticsRationale = source["analyticsRationale"];
	        this.agentId = source["agentId"];
	        this.generatedAt = source["generatedAt"];
	        this.clientEdited = source["clientEdited"];
	        this.regenerationFeedback = source["regenerationFeedback"];
	    }
	}

}

export namespace assets {
	
	export class ConflictItem {
	    key: string;
	    relDir: string;
	    fileName: string;
	    localSizeBytes: number;
	    driveSizeBytes: number;
	    driveFileId: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new ConflictItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.relDir = source["relDir"];
	        this.fileName = source["fileName"];
	        this.localSizeBytes = source["localSizeBytes"];
	        this.driveSizeBytes = source["driveSizeBytes"];
	        this.driveFileId = source["driveFileId"];
	        this.reason = source["reason"];
	    }
	}
	export class AssetItem {
	    key: string;
	    relDir: string;
	    fileName: string;
	    previewKind: string;
	    mimeType: string;
	    localPath?: string;
	    localExists: boolean;
	    driveExists: boolean;
	    isGoogleDoc?: boolean;
	    isActiveWriter: boolean;
	    localSizeBytes: number;
	    driveSizeBytes: number;
	    sizeBytes: number;
	    modifiedAt: string;
	    modifiedUnix: number;
	    status: string;
	    driveFolderId?: string;
	    driveFileId?: string;
	    driveUrl?: string;
	    syncedAt?: string;
	    noteError?: string;
	    canUpload: boolean;
	    canDownload: boolean;
	    canRename: boolean;
	    canTrash: boolean;
	    canCategorize: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AssetItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.relDir = source["relDir"];
	        this.fileName = source["fileName"];
	        this.previewKind = source["previewKind"];
	        this.mimeType = source["mimeType"];
	        this.localPath = source["localPath"];
	        this.localExists = source["localExists"];
	        this.driveExists = source["driveExists"];
	        this.isGoogleDoc = source["isGoogleDoc"];
	        this.isActiveWriter = source["isActiveWriter"];
	        this.localSizeBytes = source["localSizeBytes"];
	        this.driveSizeBytes = source["driveSizeBytes"];
	        this.sizeBytes = source["sizeBytes"];
	        this.modifiedAt = source["modifiedAt"];
	        this.modifiedUnix = source["modifiedUnix"];
	        this.status = source["status"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveFileId = source["driveFileId"];
	        this.driveUrl = source["driveUrl"];
	        this.syncedAt = source["syncedAt"];
	        this.noteError = source["noteError"];
	        this.canUpload = source["canUpload"];
	        this.canDownload = source["canDownload"];
	        this.canRename = source["canRename"];
	        this.canTrash = source["canTrash"];
	        this.canCategorize = source["canCategorize"];
	    }
	}
	export class FolderGroup {
	    relPath: string;
	    displayName: string;
	    depth: number;
	    isDrafts: boolean;
	    isRoot: boolean;
	    localExists: boolean;
	    driveFolderId?: string;
	    driveUrl?: string;
	    pin: string;
	    effectivePin: string;
	    inheritedFrom?: string;
	    folderStatus: string;
	    autoExpanded: boolean;
	    outOfSyncCount: number;
	    localOnlyCount: number;
	    driveOnlyCount: number;
	    modifiedCount: number;
	    conflictCount: number;
	    activeCount: number;
	    syncedCount: number;
	    freeableLocalCount: number;
	    freeableLocalBytes: number;
	    freeableDriveCount: number;
	    freeableDriveBytes: number;
	    items: AssetItem[];
	
	    static createFrom(source: any = {}) {
	        return new FolderGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relPath = source["relPath"];
	        this.displayName = source["displayName"];
	        this.depth = source["depth"];
	        this.isDrafts = source["isDrafts"];
	        this.isRoot = source["isRoot"];
	        this.localExists = source["localExists"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveUrl = source["driveUrl"];
	        this.pin = source["pin"];
	        this.effectivePin = source["effectivePin"];
	        this.inheritedFrom = source["inheritedFrom"];
	        this.folderStatus = source["folderStatus"];
	        this.autoExpanded = source["autoExpanded"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	        this.localOnlyCount = source["localOnlyCount"];
	        this.driveOnlyCount = source["driveOnlyCount"];
	        this.modifiedCount = source["modifiedCount"];
	        this.conflictCount = source["conflictCount"];
	        this.activeCount = source["activeCount"];
	        this.syncedCount = source["syncedCount"];
	        this.freeableLocalCount = source["freeableLocalCount"];
	        this.freeableLocalBytes = source["freeableLocalBytes"];
	        this.freeableDriveCount = source["freeableDriveCount"];
	        this.freeableDriveBytes = source["freeableDriveBytes"];
	        this.items = this.convertValues(source["items"], AssetItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ScanState {
	    localDir: string;
	    driveFolderId: string;
	    driveFolderName: string;
	    driveScanned: boolean;
	    lastSyncedAt?: string;
	    pushLocalCount: number;
	    pullDriveCount: number;
	    outOfSyncCount: number;
	    localOnlyCount: number;
	    driveOnlyCount: number;
	    modifiedCount: number;
	    conflictCount: number;
	    activeCount: number;
	    syncedCount: number;
	    draftsCount: number;
	    draftsNewDriveCount: number;
	    freeableLocalCount: number;
	    freeableLocalBytes: number;
	    categories: string[];
	    scanError?: string;
	    drafts: FolderGroup[];
	    folders: FolderGroup[];
	
	    static createFrom(source: any = {}) {
	        return new ScanState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.localDir = source["localDir"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveFolderName = source["driveFolderName"];
	        this.driveScanned = source["driveScanned"];
	        this.lastSyncedAt = source["lastSyncedAt"];
	        this.pushLocalCount = source["pushLocalCount"];
	        this.pullDriveCount = source["pullDriveCount"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	        this.localOnlyCount = source["localOnlyCount"];
	        this.driveOnlyCount = source["driveOnlyCount"];
	        this.modifiedCount = source["modifiedCount"];
	        this.conflictCount = source["conflictCount"];
	        this.activeCount = source["activeCount"];
	        this.syncedCount = source["syncedCount"];
	        this.draftsCount = source["draftsCount"];
	        this.draftsNewDriveCount = source["draftsNewDriveCount"];
	        this.freeableLocalCount = source["freeableLocalCount"];
	        this.freeableLocalBytes = source["freeableLocalBytes"];
	        this.categories = source["categories"];
	        this.scanError = source["scanError"];
	        this.drafts = this.convertValues(source["drafts"], FolderGroup);
	        this.folders = this.convertValues(source["folders"], FolderGroup);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ActionResult {
	    state: ScanState;
	    needsConfirm?: boolean;
	    confirmReason?: string;
	    message?: string;
	    conflicts?: ConflictItem[];
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], ScanState);
	        this.needsConfirm = source["needsConfirm"];
	        this.confirmReason = source["confirmReason"];
	        this.message = source["message"];
	        this.conflicts = this.convertValues(source["conflicts"], ConflictItem);
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	export class FreeUpResult {
	    state: ScanState;
	    freedCount: number;
	    freedBytes: number;
	    pinnedPaths?: string[];
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new FreeUpResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], ScanState);
	        this.freedCount = source["freedCount"];
	        this.freedBytes = source["freedBytes"];
	        this.pinnedPaths = source["pinnedPaths"];
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MigrationInfo {
	    oldDriveFolderId: string;
	    entryCount: number;
	    pinCount: number;
	    hasData: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MigrationInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.oldDriveFolderId = source["oldDriveFolderId"];
	        this.entryCount = source["entryCount"];
	        this.pinCount = source["pinCount"];
	        this.hasData = source["hasData"];
	    }
	}
	export class PreviewData {
	    key: string;
	    fileName: string;
	    previewKind: string;
	    mimeType: string;
	    url?: string;
	    text?: string;
	    zipEntries?: string[];
	    localPath?: string;
	    driveUrl?: string;
	    sizeBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new PreviewData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.fileName = source["fileName"];
	        this.previewKind = source["previewKind"];
	        this.mimeType = source["mimeType"];
	        this.url = source["url"];
	        this.text = source["text"];
	        this.zipEntries = source["zipEntries"];
	        this.localPath = source["localPath"];
	        this.driveUrl = source["driveUrl"];
	        this.sizeBytes = source["sizeBytes"];
	    }
	}

}

export namespace cache {
	
	export class Stats {
	    totalBytes: number;
	    fileCount: number;
	    uploadedBytes: number;
	    previewBytes: number;
	    draftsBytes: number;
	    toBeUploadedBytes: number;
	    maxBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new Stats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalBytes = source["totalBytes"];
	        this.fileCount = source["fileCount"];
	        this.uploadedBytes = source["uploadedBytes"];
	        this.previewBytes = source["previewBytes"];
	        this.draftsBytes = source["draftsBytes"];
	        this.toBeUploadedBytes = source["toBeUploadedBytes"];
	        this.maxBytes = source["maxBytes"];
	    }
	}
	export class ClearResult {
	    scope: string;
	    removedCount: number;
	    freedBytes: number;
	    skippedCount: number;
	    remaining: Stats;
	
	    static createFrom(source: any = {}) {
	        return new ClearResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scope = source["scope"];
	        this.removedCount = source["removedCount"];
	        this.freedBytes = source["freedBytes"];
	        this.skippedCount = source["skippedCount"];
	        this.remaining = this.convertValues(source["remaining"], Stats);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace drive {
	
	export class Item {
	    id: string;
	    name: string;
	    mimeType: string;
	    sizeBytes: number;
	    modifiedTime: string;
	    createdTime: string;
	    parents?: string[];
	    webViewLink?: string;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.mimeType = source["mimeType"];
	        this.sizeBytes = source["sizeBytes"];
	        this.modifiedTime = source["modifiedTime"];
	        this.createdTime = source["createdTime"];
	        this.parents = source["parents"];
	        this.webViewLink = source["webViewLink"];
	    }
	}
	export class RootLayout {
	    rootId: string;
	    rootName: string;
	    dumpId: string;
	    draftsId: string;
	    editorIds: Record<string, string>;
	    toBeUploadedId: string;
	    archiveId: string;
	    archiveDraftsId: string;
	    uploadedId: string;
	
	    static createFrom(source: any = {}) {
	        return new RootLayout(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rootId = source["rootId"];
	        this.rootName = source["rootName"];
	        this.dumpId = source["dumpId"];
	        this.draftsId = source["draftsId"];
	        this.editorIds = source["editorIds"];
	        this.toBeUploadedId = source["toBeUploadedId"];
	        this.archiveId = source["archiveId"];
	        this.archiveDraftsId = source["archiveDraftsId"];
	        this.uploadedId = source["uploadedId"];
	    }
	}

}

export namespace main {
	
	export class BrandBrainState {
	    profile: store.BrandProfile;
	    rawMarkdown: string;
	    presets: store.StylePreset[];
	    learnings: store.LearningEntry[];
	    skill: store.SkillStatus;
	
	    static createFrom(source: any = {}) {
	        return new BrandBrainState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profile = this.convertValues(source["profile"], store.BrandProfile);
	        this.rawMarkdown = source["rawMarkdown"];
	        this.presets = this.convertValues(source["presets"], store.StylePreset);
	        this.learnings = this.convertValues(source["learnings"], store.LearningEntry);
	        this.skill = this.convertValues(source["skill"], store.SkillStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BootstrapState {
	    version: string;
	    baseDir: string;
	    settings: store.Settings;
	    agents: store.AgentStatus[];
	    agentsFilePath: string;
	    oauth: store.OAuthStatus;
	    skill: store.SkillStatus;
	    brandBrain: BrandBrainState;
	    obs: obs.ScanState;
	    assets: assets.ScanState;
	    update: updater.UpdateInfo;
	    tasks: tasks.Task[];
	    pipeline: pipeline.Snapshot;
	    cacheBytes: number;
	    logsDir: string;
	
	    static createFrom(source: any = {}) {
	        return new BootstrapState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.baseDir = source["baseDir"];
	        this.settings = this.convertValues(source["settings"], store.Settings);
	        this.agents = this.convertValues(source["agents"], store.AgentStatus);
	        this.agentsFilePath = source["agentsFilePath"];
	        this.oauth = this.convertValues(source["oauth"], store.OAuthStatus);
	        this.skill = this.convertValues(source["skill"], store.SkillStatus);
	        this.brandBrain = this.convertValues(source["brandBrain"], BrandBrainState);
	        this.obs = this.convertValues(source["obs"], obs.ScanState);
	        this.assets = this.convertValues(source["assets"], assets.ScanState);
	        this.update = this.convertValues(source["update"], updater.UpdateInfo);
	        this.tasks = this.convertValues(source["tasks"], tasks.Task);
	        this.pipeline = this.convertValues(source["pipeline"], pipeline.Snapshot);
	        this.cacheBytes = source["cacheBytes"];
	        this.logsDir = source["logsDir"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class LocalFileInfo {
	    path: string;
	    name: string;
	    sizeBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new LocalFileInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.sizeBytes = source["sizeBytes"];
	    }
	}

}

export namespace obs {
	
	export class ConflictItem {
	    key: string;
	    sessionDate: string;
	    fileName: string;
	    localSizeBytes: number;
	    driveSizeBytes: number;
	    driveFileId: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new ConflictItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.sessionDate = source["sessionDate"];
	        this.fileName = source["fileName"];
	        this.localSizeBytes = source["localSizeBytes"];
	        this.driveSizeBytes = source["driveSizeBytes"];
	        this.driveFileId = source["driveFileId"];
	        this.reason = source["reason"];
	    }
	}
	export class ClipItem {
	    key: string;
	    sessionDate: string;
	    fileName: string;
	    kind: string;
	    sourcePath?: string;
	    rootPath?: string;
	    organizedPath?: string;
	    atRoot: boolean;
	    localExists: boolean;
	    driveExists: boolean;
	    isActiveWriter: boolean;
	    localSizeBytes: number;
	    driveSizeBytes: number;
	    sizeBytes: number;
	    modifiedAt: string;
	    modifiedUnix: number;
	    status: string;
	    driveFolderId?: string;
	    driveFileId?: string;
	    driveUrl?: string;
	    syncedAt?: string;
	    noteError?: string;
	    canUpload: boolean;
	    canDownload: boolean;
	    canRename: boolean;
	    canTrash: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ClipItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.sessionDate = source["sessionDate"];
	        this.fileName = source["fileName"];
	        this.kind = source["kind"];
	        this.sourcePath = source["sourcePath"];
	        this.rootPath = source["rootPath"];
	        this.organizedPath = source["organizedPath"];
	        this.atRoot = source["atRoot"];
	        this.localExists = source["localExists"];
	        this.driveExists = source["driveExists"];
	        this.isActiveWriter = source["isActiveWriter"];
	        this.localSizeBytes = source["localSizeBytes"];
	        this.driveSizeBytes = source["driveSizeBytes"];
	        this.sizeBytes = source["sizeBytes"];
	        this.modifiedAt = source["modifiedAt"];
	        this.modifiedUnix = source["modifiedUnix"];
	        this.status = source["status"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveFileId = source["driveFileId"];
	        this.driveUrl = source["driveUrl"];
	        this.syncedAt = source["syncedAt"];
	        this.noteError = source["noteError"];
	        this.canUpload = source["canUpload"];
	        this.canDownload = source["canDownload"];
	        this.canRename = source["canRename"];
	        this.canTrash = source["canTrash"];
	    }
	}
	export class SessionGroup {
	    sessionDate: string;
	    driveFolderId?: string;
	    driveUrl?: string;
	    pin: string;
	    folderStatus: string;
	    autoExpanded: boolean;
	    outOfSyncCount: number;
	    localOnlyCount: number;
	    driveOnlyCount: number;
	    modifiedCount: number;
	    conflictCount: number;
	    activeCount: number;
	    syncedCount: number;
	    openRootCount: number;
	    freeableLocalCount: number;
	    freeableLocalBytes: number;
	    freeableDriveCount: number;
	    freeableDriveBytes: number;
	    items: ClipItem[];
	
	    static createFrom(source: any = {}) {
	        return new SessionGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionDate = source["sessionDate"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveUrl = source["driveUrl"];
	        this.pin = source["pin"];
	        this.folderStatus = source["folderStatus"];
	        this.autoExpanded = source["autoExpanded"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	        this.localOnlyCount = source["localOnlyCount"];
	        this.driveOnlyCount = source["driveOnlyCount"];
	        this.modifiedCount = source["modifiedCount"];
	        this.conflictCount = source["conflictCount"];
	        this.activeCount = source["activeCount"];
	        this.syncedCount = source["syncedCount"];
	        this.openRootCount = source["openRootCount"];
	        this.freeableLocalCount = source["freeableLocalCount"];
	        this.freeableLocalBytes = source["freeableLocalBytes"];
	        this.freeableDriveCount = source["freeableDriveCount"];
	        this.freeableDriveBytes = source["freeableDriveBytes"];
	        this.items = this.convertValues(source["items"], ClipItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ScanState {
	    localDir: string;
	    driveFolderId: string;
	    driveFolderName: string;
	    organizeLocal: boolean;
	    driveScanned: boolean;
	    currentSessionDate: string;
	    lastSyncedAt?: string;
	    openRootCount: number;
	    outOfSyncCount: number;
	    localOnlyCount: number;
	    driveOnlyCount: number;
	    modifiedCount: number;
	    conflictCount: number;
	    activeCount: number;
	    syncedCount: number;
	    freeableLocalCount: number;
	    freeableLocalBytes: number;
	    scanError?: string;
	    sessions: SessionGroup[];
	
	    static createFrom(source: any = {}) {
	        return new ScanState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.localDir = source["localDir"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveFolderName = source["driveFolderName"];
	        this.organizeLocal = source["organizeLocal"];
	        this.driveScanned = source["driveScanned"];
	        this.currentSessionDate = source["currentSessionDate"];
	        this.lastSyncedAt = source["lastSyncedAt"];
	        this.openRootCount = source["openRootCount"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	        this.localOnlyCount = source["localOnlyCount"];
	        this.driveOnlyCount = source["driveOnlyCount"];
	        this.modifiedCount = source["modifiedCount"];
	        this.conflictCount = source["conflictCount"];
	        this.activeCount = source["activeCount"];
	        this.syncedCount = source["syncedCount"];
	        this.freeableLocalCount = source["freeableLocalCount"];
	        this.freeableLocalBytes = source["freeableLocalBytes"];
	        this.scanError = source["scanError"];
	        this.sessions = this.convertValues(source["sessions"], SessionGroup);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ActionResult {
	    state: ScanState;
	    needsConfirm?: boolean;
	    confirmReason?: string;
	    message?: string;
	    conflicts?: ConflictItem[];
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], ScanState);
	        this.needsConfirm = source["needsConfirm"];
	        this.confirmReason = source["confirmReason"];
	        this.message = source["message"];
	        this.conflicts = this.convertValues(source["conflicts"], ConflictItem);
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class FreeUpResult {
	    state: ScanState;
	    freedCount: number;
	    freedBytes: number;
	    pinnedDates?: string[];
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new FreeUpResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], ScanState);
	        this.freedCount = source["freedCount"];
	        this.freedBytes = source["freedBytes"];
	        this.pinnedDates = source["pinnedDates"];
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MigrationInfo {
	    oldDriveFolderId: string;
	    entryCount: number;
	    pinCount: number;
	    hasData: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MigrationInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.oldDriveFolderId = source["oldDriveFolderId"];
	        this.entryCount = source["entryCount"];
	        this.pinCount = source["pinCount"];
	        this.hasData = source["hasData"];
	    }
	}
	

}

export namespace pipeline {
	
	export class AIBrief {
	    presetId?: string;
	    angleNotes?: string;
	    scriptNotes?: string;
	    styleChips: string[];
	
	    static createFrom(source: any = {}) {
	        return new AIBrief(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.presetId = source["presetId"];
	        this.angleNotes = source["angleNotes"];
	        this.scriptNotes = source["scriptNotes"];
	        this.styleChips = source["styleChips"];
	    }
	}
	export class AgentPromptInfo {
	    shortId: string;
	    bundleDir: string;
	    videoPath: string;
	    contextPath: string;
	    outputPath: string;
	    prompt: string;
	    cliHint: string;
	
	    static createFrom(source: any = {}) {
	        return new AgentPromptInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.shortId = source["shortId"];
	        this.bundleDir = source["bundleDir"];
	        this.videoPath = source["videoPath"];
	        this.contextPath = source["contextPath"];
	        this.outputPath = source["outputPath"];
	        this.prompt = source["prompt"];
	        this.cliHint = source["cliHint"];
	    }
	}
	export class FeedbackNote {
	    timestampSec: number;
	    timestampLabel: string;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new FeedbackNote(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestampSec = source["timestampSec"];
	        this.timestampLabel = source["timestampLabel"];
	        this.text = source["text"];
	    }
	}
	export class FeedbackRound {
	    version: number;
	    createdAt: string;
	    summary: string;
	    notes: FeedbackNote[];
	
	    static createFrom(source: any = {}) {
	        return new FeedbackRound(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	        this.summary = source["summary"];
	        this.notes = this.convertValues(source["notes"], FeedbackNote);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class VersionInfo {
	    version: number;
	    fileName: string;
	    driveFileId: string;
	    sizeBytes: number;
	    modifiedTime: string;
	    uploadedAt: string;
	    cached: boolean;
	
	    static createFrom(source: any = {}) {
	        return new VersionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.fileName = source["fileName"];
	        this.driveFileId = source["driveFileId"];
	        this.sizeBytes = source["sizeBytes"];
	        this.modifiedTime = source["modifiedTime"];
	        this.uploadedAt = source["uploadedAt"];
	        this.cached = source["cached"];
	    }
	}
	export class ShortState {
	    schemaVersion: number;
	    shortId: string;
	    displayName?: string;
	    editor: string;
	    stage: string;
	    aiStatus: string;
	    latestVersion: number;
	    approvedVersion: number;
	    versions: VersionInfo[];
	    feedbackRounds: FeedbackRound[];
	    singleShortConfirmed?: boolean;
	    hasDistinctGroups?: boolean;
	    aiBrief?: AIBrief;
	    lastConversationId?: string;
	    meta?: ai.MetaData;
	    aiError?: string;
	    driveFolderId?: string;
	    driveFolderUrl?: string;
	    youtubeUrl?: string;
	    publishedAt?: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ShortState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schemaVersion = source["schemaVersion"];
	        this.shortId = source["shortId"];
	        this.displayName = source["displayName"];
	        this.editor = source["editor"];
	        this.stage = source["stage"];
	        this.aiStatus = source["aiStatus"];
	        this.latestVersion = source["latestVersion"];
	        this.approvedVersion = source["approvedVersion"];
	        this.versions = this.convertValues(source["versions"], VersionInfo);
	        this.feedbackRounds = this.convertValues(source["feedbackRounds"], FeedbackRound);
	        this.singleShortConfirmed = source["singleShortConfirmed"];
	        this.hasDistinctGroups = source["hasDistinctGroups"];
	        this.aiBrief = this.convertValues(source["aiBrief"], AIBrief);
	        this.lastConversationId = source["lastConversationId"];
	        this.meta = this.convertValues(source["meta"], ai.MetaData);
	        this.aiError = source["aiError"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveFolderUrl = source["driveFolderUrl"];
	        this.youtubeUrl = source["youtubeUrl"];
	        this.publishedAt = source["publishedAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class FeedbackResult {
	    state: ShortState;
	    copyMessage: string;
	
	    static createFrom(source: any = {}) {
	        return new FeedbackResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], ShortState);
	        this.copyMessage = source["copyMessage"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class LooseFile {
	    driveFileId: string;
	    name: string;
	    editor: string;
	    parentId: string;
	    sizeBytes: number;
	    modifiedTime: string;
	    webViewLink?: string;
	
	    static createFrom(source: any = {}) {
	        return new LooseFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driveFileId = source["driveFileId"];
	        this.name = source["name"];
	        this.editor = source["editor"];
	        this.parentId = source["parentId"];
	        this.sizeBytes = source["sizeBytes"];
	        this.modifiedTime = source["modifiedTime"];
	        this.webViewLink = source["webViewLink"];
	    }
	}
	export class PlaybackResult {
	    url: string;
	    localPath: string;
	    cacheHit: boolean;
	    fileName: string;
	    sizeBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new PlaybackResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.localPath = source["localPath"];
	        this.cacheHit = source["cacheHit"];
	        this.fileName = source["fileName"];
	        this.sizeBytes = source["sizeBytes"];
	    }
	}
	
	export class Snapshot {
	    layout: drive.RootLayout;
	    drafts: ShortState[];
	    toBeUploaded: ShortState[];
	    uploaded: ShortState[];
	    looseDrafts: LooseFile[];
	    lastSyncedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.layout = this.convertValues(source["layout"], drive.RootLayout);
	        this.drafts = this.convertValues(source["drafts"], ShortState);
	        this.toBeUploaded = this.convertValues(source["toBeUploaded"], ShortState);
	        this.uploaded = this.convertValues(source["uploaded"], ShortState);
	        this.looseDrafts = this.convertValues(source["looseDrafts"], LooseFile);
	        this.lastSyncedAt = source["lastSyncedAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace store {
	
	export class AgentStatus {
	    id: string;
	    name: string;
	    description: string;
	    protocol: string;
	    command: string;
	    aliases?: string[];
	    args: string[];
	    runCommand?: string;
	    runArgs?: string[];
	    promptVia?: string;
	    outputFormat?: string;
	    env?: Record<string, string>;
	    modelsCommand?: string;
	    modelsArgs?: string[];
	    available: boolean;
	    resolvedCommand?: string;
	
	    static createFrom(source: any = {}) {
	        return new AgentStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.protocol = source["protocol"];
	        this.command = source["command"];
	        this.aliases = source["aliases"];
	        this.args = source["args"];
	        this.runCommand = source["runCommand"];
	        this.runArgs = source["runArgs"];
	        this.promptVia = source["promptVia"];
	        this.outputFormat = source["outputFormat"];
	        this.env = source["env"];
	        this.modelsCommand = source["modelsCommand"];
	        this.modelsArgs = source["modelsArgs"];
	        this.available = source["available"];
	        this.resolvedCommand = source["resolvedCommand"];
	    }
	}
	export class BrandProfile {
	    nicheAndAudience: string;
	    voiceAndTone?: string;
	    titleTargetChars: number;
	    hookStyles?: string[];
	    includeShortsTag: boolean;
	    descriptionTemplate?: string;
	    bannedPhrases?: string[];
	    winningExamples: string[];
	    avoidExamples?: string[];
	    avoidAndCta: string;
	    analyticsNotes: string;
	
	    static createFrom(source: any = {}) {
	        return new BrandProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nicheAndAudience = source["nicheAndAudience"];
	        this.voiceAndTone = source["voiceAndTone"];
	        this.titleTargetChars = source["titleTargetChars"];
	        this.hookStyles = source["hookStyles"];
	        this.includeShortsTag = source["includeShortsTag"];
	        this.descriptionTemplate = source["descriptionTemplate"];
	        this.bannedPhrases = source["bannedPhrases"];
	        this.winningExamples = source["winningExamples"];
	        this.avoidExamples = source["avoidExamples"];
	        this.avoidAndCta = source["avoidAndCta"];
	        this.analyticsNotes = source["analyticsNotes"];
	    }
	}
	export class LearningEntry {
	    timestamp: string;
	    shortId: string;
	    agentId?: string;
	    presetId?: string;
	    aiSuggestedTitles?: string[];
	    finalTitle: string;
	    chosenIndex: number;
	    clientEdited: boolean;
	    reasonTags?: string[];
	    regenerationFeedback?: string[];
	    finalTags?: string[];
	    action: string;
	
	    static createFrom(source: any = {}) {
	        return new LearningEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = source["timestamp"];
	        this.shortId = source["shortId"];
	        this.agentId = source["agentId"];
	        this.presetId = source["presetId"];
	        this.aiSuggestedTitles = source["aiSuggestedTitles"];
	        this.finalTitle = source["finalTitle"];
	        this.chosenIndex = source["chosenIndex"];
	        this.clientEdited = source["clientEdited"];
	        this.reasonTags = source["reasonTags"];
	        this.regenerationFeedback = source["regenerationFeedback"];
	        this.finalTags = source["finalTags"];
	        this.action = source["action"];
	    }
	}
	export class OAuthStatus {
	    hasClientSecret: boolean;
	    hasToken: boolean;
	    needsReconnect?: boolean;
	    authError?: string;
	    clientIdPreview?: string;
	    clientSecretPath: string;
	    tokenPath: string;
	
	    static createFrom(source: any = {}) {
	        return new OAuthStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasClientSecret = source["hasClientSecret"];
	        this.hasToken = source["hasToken"];
	        this.needsReconnect = source["needsReconnect"];
	        this.authError = source["authError"];
	        this.clientIdPreview = source["clientIdPreview"];
	        this.clientSecretPath = source["clientSecretPath"];
	        this.tokenPath = source["tokenPath"];
	    }
	}
	export class Settings {
	    theme: string;
	    driveRootFolderId: string;
	    driveRootFolderName: string;
	    initialEditor: string;
	    cacheDir: string;
	    maxCacheGb: number;
	    activeAgentId: string;
	    agentEffort: string;
	    agentModels: Record<string, string>;
	    extraContextDirs: string[];
	    obsLocalDir: string;
	    obsDriveFolderId: string;
	    obsDriveFolderName: string;
	    obsOrganizeLocal: boolean;
	    assetsLocalDir: string;
	    assetsDriveFolderId: string;
	    assetsDriveFolderName: string;
	    autoCheckUpdates: boolean;
	    sidebarCollapsed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.driveRootFolderId = source["driveRootFolderId"];
	        this.driveRootFolderName = source["driveRootFolderName"];
	        this.initialEditor = source["initialEditor"];
	        this.cacheDir = source["cacheDir"];
	        this.maxCacheGb = source["maxCacheGb"];
	        this.activeAgentId = source["activeAgentId"];
	        this.agentEffort = source["agentEffort"];
	        this.agentModels = source["agentModels"];
	        this.extraContextDirs = source["extraContextDirs"];
	        this.obsLocalDir = source["obsLocalDir"];
	        this.obsDriveFolderId = source["obsDriveFolderId"];
	        this.obsDriveFolderName = source["obsDriveFolderName"];
	        this.obsOrganizeLocal = source["obsOrganizeLocal"];
	        this.assetsLocalDir = source["assetsLocalDir"];
	        this.assetsDriveFolderId = source["assetsDriveFolderId"];
	        this.assetsDriveFolderName = source["assetsDriveFolderName"];
	        this.autoCheckUpdates = source["autoCheckUpdates"];
	        this.sidebarCollapsed = source["sidebarCollapsed"];
	    }
	}
	export class SkillStatus {
	    coreSkillPath: string;
	    auditSkillPath: string;
	    agentSkillPath: string;
	    agentSkillInstalled: boolean;
	    channelProfilePath: string;
	    learningsPath: string;
	    learningsCount: number;
	
	    static createFrom(source: any = {}) {
	        return new SkillStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.coreSkillPath = source["coreSkillPath"];
	        this.auditSkillPath = source["auditSkillPath"];
	        this.agentSkillPath = source["agentSkillPath"];
	        this.agentSkillInstalled = source["agentSkillInstalled"];
	        this.channelProfilePath = source["channelProfilePath"];
	        this.learningsPath = source["learningsPath"];
	        this.learningsCount = source["learningsCount"];
	    }
	}
	export class StylePreset {
	    id: string;
	    name: string;
	    description: string;
	    hookStyles: string[];
	    instructions: string;
	
	    static createFrom(source: any = {}) {
	        return new StylePreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.hookStyles = source["hookStyles"];
	        this.instructions = source["instructions"];
	    }
	}

}

export namespace tasks {
	
	export class Task {
	    id: string;
	    kind: string;
	    title: string;
	    detail: string;
	    shortId?: string;
	    stage?: string;
	    progress: number;
	    status: string;
	    cancellable: boolean;
	    error?: string;
	    startedAt: string;
	    endedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new Task(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.detail = source["detail"];
	        this.shortId = source["shortId"];
	        this.stage = source["stage"];
	        this.progress = source["progress"];
	        this.status = source["status"];
	        this.cancellable = source["cancellable"];
	        this.error = source["error"];
	        this.startedAt = source["startedAt"];
	        this.endedAt = source["endedAt"];
	    }
	}

}

export namespace updater {
	
	export class UpdateInfo {
	    currentVersion: string;
	    latestVersion: string;
	    tagName: string;
	    releaseName: string;
	    releaseNotes: string;
	    releaseUrl: string;
	    publishedAt: string;
	    assetName: string;
	    assetUrl: string;
	    assetSize: number;
	    sha256Url?: string;
	    updateAvailable: boolean;
	    canSelfUpdate: boolean;
	    exePath?: string;
	    updatesDir?: string;
	    checkedAt: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.tagName = source["tagName"];
	        this.releaseName = source["releaseName"];
	        this.releaseNotes = source["releaseNotes"];
	        this.releaseUrl = source["releaseUrl"];
	        this.publishedAt = source["publishedAt"];
	        this.assetName = source["assetName"];
	        this.assetUrl = source["assetUrl"];
	        this.assetSize = source["assetSize"];
	        this.sha256Url = source["sha256Url"];
	        this.updateAvailable = source["updateAvailable"];
	        this.canSelfUpdate = source["canSelfUpdate"];
	        this.exePath = source["exePath"];
	        this.updatesDir = source["updatesDir"];
	        this.checkedAt = source["checkedAt"];
	        this.error = source["error"];
	    }
	}

}

