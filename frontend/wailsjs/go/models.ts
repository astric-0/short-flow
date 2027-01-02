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
	    thumbnailUrl?: string;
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
	        this.thumbnailUrl = source["thumbnailUrl"];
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
	export class OrganizeApplyItem {
	    itemKey: string;
	    action: string;
	    targetCategory: string;
	    newFileName: string;
	
	    static createFrom(source: any = {}) {
	        return new OrganizeApplyItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemKey = source["itemKey"];
	        this.action = source["action"];
	        this.targetCategory = source["targetCategory"];
	        this.newFileName = source["newFileName"];
	    }
	}
	export class OrganizeApplyResult {
	    state: ScanState;
	    movedCount: number;
	    trashedCount: number;
	    skippedCount: number;
	    createdFolders?: string[];
	    message: string;
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new OrganizeApplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], ScanState);
	        this.movedCount = source["movedCount"];
	        this.trashedCount = source["trashedCount"];
	        this.skippedCount = source["skippedCount"];
	        this.createdFolders = source["createdFolders"];
	        this.message = source["message"];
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
	export class OrganizeDraftProposal {
	    itemKey: string;
	    fileName: string;
	    relDir: string;
	    status: string;
	    localPath?: string;
	    previewUrl?: string;
	    width?: number;
	    height?: number;
	    sizeBytes: number;
	    isDuplicate: boolean;
	    duplicateOf?: string;
	    action: string;
	    description: string;
	    targetCategory: string;
	    createFolder: boolean;
	    newFileName: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new OrganizeDraftProposal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemKey = source["itemKey"];
	        this.fileName = source["fileName"];
	        this.relDir = source["relDir"];
	        this.status = source["status"];
	        this.localPath = source["localPath"];
	        this.previewUrl = source["previewUrl"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.sizeBytes = source["sizeBytes"];
	        this.isDuplicate = source["isDuplicate"];
	        this.duplicateOf = source["duplicateOf"];
	        this.action = source["action"];
	        this.description = source["description"];
	        this.targetCategory = source["targetCategory"];
	        this.createFolder = source["createFolder"];
	        this.newFileName = source["newFileName"];
	        this.reason = source["reason"];
	    }
	}
	export class OrganizeDraftPlan {
	    summary: string;
	    existingCategories: string[];
	    proposals: OrganizeDraftProposal[];
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new OrganizeDraftPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.summary = source["summary"];
	        this.existingCategories = source["existingCategories"];
	        this.proposals = this.convertValues(source["proposals"], OrganizeDraftProposal);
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

export namespace clips {
	
	export class ClipRef {
	    id: string;
	    videoId: string;
	    title: string;
	    startSec: number;
	    endSec: number;
	    status: string;
	    captionStatus: string;
	    lineCount: number;
	
	    static createFrom(source: any = {}) {
	        return new ClipRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.videoId = source["videoId"];
	        this.title = source["title"];
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.status = source["status"];
	        this.captionStatus = source["captionStatus"];
	        this.lineCount = source["lineCount"];
	    }
	}
	export class ProjectSummary {
	    id: string;
	    folderName: string;
	    localDir?: string;
	    title: string;
	    goal?: string;
	    createdAt: string;
	    updatedAt: string;
	    videoCount: number;
	    clipCount: number;
	    downloadedCount: number;
	    readyCaptionCount: number;
	    usedCaptionCount: number;
	    driveFolderId?: string;
	    driveUrl?: string;
	    syncStatus: string;
	    hasLocal: boolean;
	    hasDrive: boolean;
	    clips?: ClipRef[];
	
	    static createFrom(source: any = {}) {
	        return new ProjectSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.folderName = source["folderName"];
	        this.localDir = source["localDir"];
	        this.title = source["title"];
	        this.goal = source["goal"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.videoCount = source["videoCount"];
	        this.clipCount = source["clipCount"];
	        this.downloadedCount = source["downloadedCount"];
	        this.readyCaptionCount = source["readyCaptionCount"];
	        this.usedCaptionCount = source["usedCaptionCount"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveUrl = source["driveUrl"];
	        this.syncStatus = source["syncStatus"];
	        this.hasLocal = source["hasLocal"];
	        this.hasDrive = source["hasDrive"];
	        this.clips = this.convertValues(source["clips"], ClipRef);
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
	    driveConnected: boolean;
	    lastSyncedAt?: string;
	    totalProjects: number;
	    outOfSyncCount: number;
	    error?: string;
	    projects: ProjectSummary[];
	
	    static createFrom(source: any = {}) {
	        return new ScanState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.localDir = source["localDir"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveFolderName = source["driveFolderName"];
	        this.driveConnected = source["driveConnected"];
	        this.lastSyncedAt = source["lastSyncedAt"];
	        this.totalProjects = source["totalProjects"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	        this.error = source["error"];
	        this.projects = this.convertValues(source["projects"], ProjectSummary);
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
	    action: string;
	    succeeded: number;
	    skipped: number;
	    failed: number;
	    message: string;
	    details?: string[];
	    state: ScanState;
	
	    static createFrom(source: any = {}) {
	        return new ActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.succeeded = source["succeeded"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	        this.message = source["message"];
	        this.details = source["details"];
	        this.state = this.convertValues(source["state"], ScanState);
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
	export class CaptionExpression {
	    emotion?: string;
	    rationale?: string;
	    fontFamily?: string;
	    fontWeight?: number;
	    italic?: boolean;
	    textCase?: string;
	    pixelSize?: number;
	    letterSpacing?: number;
	    lineHeight?: number;
	    color?: string;
	    outlineColor?: string;
	    outlineWidth?: number;
	    shadowStyle?: string;
	    shadowColor?: string;
	    accentRule?: string;
	    accentColor?: string;
	    highlightPill?: boolean;
	    highlightColor?: string;
	    rotation?: number;
	    scalePeak?: number;
	    opacity?: number;
	    yOffsetPct?: number;
	    animIn?: string;
	    animOut?: string;
	    multiline?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CaptionExpression(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.emotion = source["emotion"];
	        this.rationale = source["rationale"];
	        this.fontFamily = source["fontFamily"];
	        this.fontWeight = source["fontWeight"];
	        this.italic = source["italic"];
	        this.textCase = source["textCase"];
	        this.pixelSize = source["pixelSize"];
	        this.letterSpacing = source["letterSpacing"];
	        this.lineHeight = source["lineHeight"];
	        this.color = source["color"];
	        this.outlineColor = source["outlineColor"];
	        this.outlineWidth = source["outlineWidth"];
	        this.shadowStyle = source["shadowStyle"];
	        this.shadowColor = source["shadowColor"];
	        this.accentRule = source["accentRule"];
	        this.accentColor = source["accentColor"];
	        this.highlightPill = source["highlightPill"];
	        this.highlightColor = source["highlightColor"];
	        this.rotation = source["rotation"];
	        this.scalePeak = source["scalePeak"];
	        this.opacity = source["opacity"];
	        this.yOffsetPct = source["yOffsetPct"];
	        this.animIn = source["animIn"];
	        this.animOut = source["animOut"];
	        this.multiline = source["multiline"];
	    }
	}
	export class WordTiming {
	    word: string;
	    startSec: number;
	    endSec: number;
	    confidence?: number;
	
	    static createFrom(source: any = {}) {
	        return new WordTiming(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.word = source["word"];
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.confidence = source["confidence"];
	    }
	}
	export class CaptionLine {
	    id: string;
	    startSec: number;
	    endSec: number;
	    speaker: string;
	    text: string;
	    unclear?: boolean;
	    emojis?: string[];
	    confidence?: number;
	    words?: WordTiming[];
	    effect?: string;
	    placement?: string;
	    emotion?: string;
	    multiline?: boolean;
	    staticColor?: string;
	    staticAccentColor?: string;
	    expression?: CaptionExpression;
	
	    static createFrom(source: any = {}) {
	        return new CaptionLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.speaker = source["speaker"];
	        this.text = source["text"];
	        this.unclear = source["unclear"];
	        this.emojis = source["emojis"];
	        this.confidence = source["confidence"];
	        this.words = this.convertValues(source["words"], WordTiming);
	        this.effect = source["effect"];
	        this.placement = source["placement"];
	        this.emotion = source["emotion"];
	        this.multiline = source["multiline"];
	        this.staticColor = source["staticColor"];
	        this.staticAccentColor = source["staticAccentColor"];
	        this.expression = this.convertValues(source["expression"], CaptionExpression);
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
	export class ChatMessage {
	    id: string;
	    role: string;
	    text: string;
	    timestamp: string;
	    eventTag?: string;
	
	    static createFrom(source: any = {}) {
	        return new ChatMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.role = source["role"];
	        this.text = source["text"];
	        this.timestamp = source["timestamp"];
	        this.eventTag = source["eventTag"];
	    }
	}
	export class ClipItem {
	    id: string;
	    videoId: string;
	    title: string;
	    startSec: number;
	    endSec: number;
	    order: number;
	    tags?: string[];
	    reason?: string;
	    source: string;
	    status: string;
	    captionStatus: string;
	    verification: string;
	    verificationNote?: string;
	    commentRefs?: string[];
	    videoFileName?: string;
	    videoPreviewUrl?: string;
	    srtFileName?: string;
	    captionFileName?: string;
	    speakerAliases?: Record<string, string>;
	    lines?: CaptionLine[];
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ClipItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.videoId = source["videoId"];
	        this.title = source["title"];
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.order = source["order"];
	        this.tags = source["tags"];
	        this.reason = source["reason"];
	        this.source = source["source"];
	        this.status = source["status"];
	        this.captionStatus = source["captionStatus"];
	        this.verification = source["verification"];
	        this.verificationNote = source["verificationNote"];
	        this.commentRefs = source["commentRefs"];
	        this.videoFileName = source["videoFileName"];
	        this.videoPreviewUrl = source["videoPreviewUrl"];
	        this.srtFileName = source["srtFileName"];
	        this.captionFileName = source["captionFileName"];
	        this.speakerAliases = source["speakerAliases"];
	        this.lines = this.convertValues(source["lines"], CaptionLine);
	        this.createdAt = source["createdAt"];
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
	
	export class DownloadItem {
	    id: string;
	    sourceType: string;
	    projectId?: string;
	    projectTitle?: string;
	    clipId?: string;
	    videoId: string;
	    url: string;
	    title: string;
	    startSec?: number;
	    endSec?: number;
	    paddingSec?: number;
	    quality?: string;
	    concurrentFragments?: number;
	    outDir: string;
	    outputFile?: string;
	    outputPath?: string;
	    status: string;
	    progress: number;
	    speed?: string;
	    eta?: string;
	    detail?: string;
	    error?: string;
	    forcedStart?: boolean;
	    createdAt: string;
	    startedAt?: string;
	    endedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new DownloadItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.sourceType = source["sourceType"];
	        this.projectId = source["projectId"];
	        this.projectTitle = source["projectTitle"];
	        this.clipId = source["clipId"];
	        this.videoId = source["videoId"];
	        this.url = source["url"];
	        this.title = source["title"];
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.paddingSec = source["paddingSec"];
	        this.quality = source["quality"];
	        this.concurrentFragments = source["concurrentFragments"];
	        this.outDir = source["outDir"];
	        this.outputFile = source["outputFile"];
	        this.outputPath = source["outputPath"];
	        this.status = source["status"];
	        this.progress = source["progress"];
	        this.speed = source["speed"];
	        this.eta = source["eta"];
	        this.detail = source["detail"];
	        this.error = source["error"];
	        this.forcedStart = source["forcedStart"];
	        this.createdAt = source["createdAt"];
	        this.startedAt = source["startedAt"];
	        this.endedAt = source["endedAt"];
	    }
	}
	export class DownloadState {
	    maxParallel: number;
	    defaultFragments: number;
	    defaultOutDir: string;
	    defaultQuality: string;
	    runningCount: number;
	    queuedCount: number;
	    completedCount: number;
	    failedCount: number;
	    items: DownloadItem[];
	
	    static createFrom(source: any = {}) {
	        return new DownloadState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.maxParallel = source["maxParallel"];
	        this.defaultFragments = source["defaultFragments"];
	        this.defaultOutDir = source["defaultOutDir"];
	        this.defaultQuality = source["defaultQuality"];
	        this.runningCount = source["runningCount"];
	        this.queuedCount = source["queuedCount"];
	        this.completedCount = source["completedCount"];
	        this.failedCount = source["failedCount"];
	        this.items = this.convertValues(source["items"], DownloadItem);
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
	export class VideoSource {
	    id: string;
	    url: string;
	    title: string;
	    channel?: string;
	    durationSec?: number;
	    thumbnailUrl?: string;
	    publishedAt?: string;
	    embedAllowed: boolean;
	    ingestStatus: string;
	    ingestError?: string;
	    hasTranscript: boolean;
	    hasComments: boolean;
	    commentsCount?: number;
	    hasAudioPeaks: boolean;
	    summary?: string;
	    addedAt: string;
	    analyzedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new VideoSource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.url = source["url"];
	        this.title = source["title"];
	        this.channel = source["channel"];
	        this.durationSec = source["durationSec"];
	        this.thumbnailUrl = source["thumbnailUrl"];
	        this.publishedAt = source["publishedAt"];
	        this.embedAllowed = source["embedAllowed"];
	        this.ingestStatus = source["ingestStatus"];
	        this.ingestError = source["ingestError"];
	        this.hasTranscript = source["hasTranscript"];
	        this.hasComments = source["hasComments"];
	        this.commentsCount = source["commentsCount"];
	        this.hasAudioPeaks = source["hasAudioPeaks"];
	        this.summary = source["summary"];
	        this.addedAt = source["addedAt"];
	        this.analyzedAt = source["analyzedAt"];
	    }
	}
	export class ScoutOption {
	    id: string;
	    label: string;
	    hint?: string;
	    recommended?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ScoutOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.hint = source["hint"];
	        this.recommended = source["recommended"];
	    }
	}
	export class ScoutQuestion {
	    id: string;
	    prompt: string;
	    multiSelect?: boolean;
	    options?: ScoutOption[];
	
	    static createFrom(source: any = {}) {
	        return new ScoutQuestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.prompt = source["prompt"];
	        this.multiSelect = source["multiSelect"];
	        this.options = this.convertValues(source["options"], ScoutOption);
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
	export class ScoutPulse {
	    understanding?: string;
	    doing?: string;
	    next?: string;
	
	    static createFrom(source: any = {}) {
	        return new ScoutPulse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.understanding = source["understanding"];
	        this.doing = source["doing"];
	        this.next = source["next"];
	    }
	}
	export class Project {
	    id: string;
	    folderName: string;
	    localDir?: string;
	    title: string;
	    goal?: string;
	    createdAt: string;
	    updatedAt: string;
	    driveFolderId?: string;
	    driveUrl?: string;
	    syncStatus: string;
	    hasLocal: boolean;
	    hasDrive: boolean;
	    headConversationId?: string;
	    pendingEvents?: string[];
	    pulse?: ScoutPulse;
	    pendingQuestions?: ScoutQuestion[];
	    chatLog?: ChatMessage[];
	    videos?: VideoSource[];
	    clips?: ClipItem[];
	    speakerAliases?: Record<string, string>;
	    contentIdeas?: string[];
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.folderName = source["folderName"];
	        this.localDir = source["localDir"];
	        this.title = source["title"];
	        this.goal = source["goal"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveUrl = source["driveUrl"];
	        this.syncStatus = source["syncStatus"];
	        this.hasLocal = source["hasLocal"];
	        this.hasDrive = source["hasDrive"];
	        this.headConversationId = source["headConversationId"];
	        this.pendingEvents = source["pendingEvents"];
	        this.pulse = this.convertValues(source["pulse"], ScoutPulse);
	        this.pendingQuestions = this.convertValues(source["pendingQuestions"], ScoutQuestion);
	        this.chatLog = this.convertValues(source["chatLog"], ChatMessage);
	        this.videos = this.convertValues(source["videos"], VideoSource);
	        this.clips = this.convertValues(source["clips"], ClipItem);
	        this.speakerAliases = source["speakerAliases"];
	        this.contentIdeas = source["contentIdeas"];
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
	
	
	
	
	
	export class ScoutTurnResult {
	    project: Project;
	    assistantReply: string;
	    followUpPrompts?: string[];
	    clipsChanged: number;
	
	    static createFrom(source: any = {}) {
	        return new ScoutTurnResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.project = this.convertValues(source["project"], Project);
	        this.assistantReply = source["assistantReply"];
	        this.followUpPrompts = source["followUpPrompts"];
	        this.clipsChanged = source["clipsChanged"];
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
	export class ToolPaths {
	    ytDlp: string;
	    ffmpeg: string;
	    ffprobe: string;
	    jsRuntime: string;
	    jsRuntimePath: string;
	
	    static createFrom(source: any = {}) {
	        return new ToolPaths(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ytDlp = source["ytDlp"];
	        this.ffmpeg = source["ffmpeg"];
	        this.ffprobe = source["ffprobe"];
	        this.jsRuntime = source["jsRuntime"];
	        this.jsRuntimePath = source["jsRuntimePath"];
	    }
	}
	
	export class WhisperModelSpec {
	    name: string;
	    label: string;
	    sizeLabel: string;
	    downloadUrl: string;
	    fileName: string;
	    notes: string;
	
	    static createFrom(source: any = {}) {
	        return new WhisperModelSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.label = source["label"];
	        this.sizeLabel = source["sizeLabel"];
	        this.downloadUrl = source["downloadUrl"];
	        this.fileName = source["fileName"];
	        this.notes = source["notes"];
	    }
	}
	export class WhisperStatus {
	    installed: boolean;
	    binaryPath?: string;
	    source?: string;
	    modelsDir: string;
	    installedModels: string[];
	    activeModel: string;
	    captionMode: string;
	    catalog: WhisperModelSpec[];
	
	    static createFrom(source: any = {}) {
	        return new WhisperStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.installed = source["installed"];
	        this.binaryPath = source["binaryPath"];
	        this.source = source["source"];
	        this.modelsDir = source["modelsDir"];
	        this.installedModels = source["installedModels"];
	        this.activeModel = source["activeModel"];
	        this.captionMode = source["captionMode"];
	        this.catalog = this.convertValues(source["catalog"], WhisperModelSpec);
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
	
	export class YtDlpAuthConfig {
	    browser: string;
	    cookieFile: string;
	
	    static createFrom(source: any = {}) {
	        return new YtDlpAuthConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.browser = source["browser"];
	        this.cookieFile = source["cookieFile"];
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
	    thumbnailLink?: string;
	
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
	        this.thumbnailLink = source["thumbnailLink"];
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

export namespace editor {
	
	export class AudioDefaults {
	    targetLufs: number;
	    bgmDuckDb: number;
	    cutMusicOnPunchline: boolean;
	    sfxPalette?: string;
	
	    static createFrom(source: any = {}) {
	        return new AudioDefaults(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetLufs = source["targetLufs"];
	        this.bgmDuckDb = source["bgmDuckDb"];
	        this.cutMusicOnPunchline = source["cutMusicOnPunchline"];
	        this.sfxPalette = source["sfxPalette"];
	    }
	}
	export class AudioPeak {
	    timeSec: number;
	    rmsDb: number;
	    peakDb: number;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new AudioPeak(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timeSec = source["timeSec"];
	        this.rmsDb = source["rmsDb"];
	        this.peakDb = source["peakDb"];
	        this.kind = source["kind"];
	    }
	}
	export class BGMSegment {
	    startSec: number;
	    endSec: number;
	    path: string;
	    name?: string;
	    volumeDb: number;
	    startOffsetSec?: number;
	    license?: string;
	    attributionText?: string;
	    artist?: string;
	    source?: string;
	
	    static createFrom(source: any = {}) {
	        return new BGMSegment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.path = source["path"];
	        this.name = source["name"];
	        this.volumeDb = source["volumeDb"];
	        this.startOffsetSec = source["startOffsetSec"];
	        this.license = source["license"];
	        this.attributionText = source["attributionText"];
	        this.artist = source["artist"];
	        this.source = source["source"];
	    }
	}
	export class BGMConfig {
	    path?: string;
	    name?: string;
	    volumeDb: number;
	    enabled: boolean;
	    notes?: string;
	    license?: string;
	    attributionText?: string;
	    artist?: string;
	    source?: string;
	    autoDuck?: boolean;
	    duckDepthDb?: number;
	    cutOnPunchline?: boolean;
	    startOffsetSec?: number;
	    integratedLufs?: number;
	    segments?: BGMSegment[];
	
	    static createFrom(source: any = {}) {
	        return new BGMConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.volumeDb = source["volumeDb"];
	        this.enabled = source["enabled"];
	        this.notes = source["notes"];
	        this.license = source["license"];
	        this.attributionText = source["attributionText"];
	        this.artist = source["artist"];
	        this.source = source["source"];
	        this.autoDuck = source["autoDuck"];
	        this.duckDepthDb = source["duckDepthDb"];
	        this.cutOnPunchline = source["cutOnPunchline"];
	        this.startOffsetSec = source["startOffsetSec"];
	        this.integratedLufs = source["integratedLufs"];
	        this.segments = this.convertValues(source["segments"], BGMSegment);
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
	export class BGMHistoryItem {
	    id: string;
	    title: string;
	    artist?: string;
	    source: string;
	    assetPath?: string;
	    previewUrl?: string;
	    downloadUrl?: string;
	    license?: string;
	    attributionText?: string;
	    durationSec?: number;
	    bpm?: number;
	    mood?: string;
	    reason?: string;
	    volumeDb?: number;
	    searchQuery?: string;
	    // Go type: time
	    addedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new BGMHistoryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.artist = source["artist"];
	        this.source = source["source"];
	        this.assetPath = source["assetPath"];
	        this.previewUrl = source["previewUrl"];
	        this.downloadUrl = source["downloadUrl"];
	        this.license = source["license"];
	        this.attributionText = source["attributionText"];
	        this.durationSec = source["durationSec"];
	        this.bpm = source["bpm"];
	        this.mood = source["mood"];
	        this.reason = source["reason"];
	        this.volumeDb = source["volumeDb"];
	        this.searchQuery = source["searchQuery"];
	        this.addedAt = this.convertValues(source["addedAt"], null);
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
	
	export class CaptionBaseline {
	    font?: string;
	    primaryColor?: string;
	    accentColor?: string;
	    highlightRule?: string;
	    highlightPill?: boolean;
	    mainYPositionPct?: number;
	    teammateColor?: string;
	    teammateSide?: string;
	
	    static createFrom(source: any = {}) {
	        return new CaptionBaseline(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.font = source["font"];
	        this.primaryColor = source["primaryColor"];
	        this.accentColor = source["accentColor"];
	        this.highlightRule = source["highlightRule"];
	        this.highlightPill = source["highlightPill"];
	        this.mainYPositionPct = source["mainYPositionPct"];
	        this.teammateColor = source["teammateColor"];
	        this.teammateSide = source["teammateSide"];
	    }
	}
	export class CaptionStyle {
	    font: string;
	    wordsPerChunk: number[];
	    yPositionPct: number;
	    highlightRule: string;
	    primaryColor: string;
	    accentColor: string;
	    strokePx: number;
	    timingOffsetMs: number;
	    animationStyle?: string;
	
	    static createFrom(source: any = {}) {
	        return new CaptionStyle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.font = source["font"];
	        this.wordsPerChunk = source["wordsPerChunk"];
	        this.yPositionPct = source["yPositionPct"];
	        this.highlightRule = source["highlightRule"];
	        this.primaryColor = source["primaryColor"];
	        this.accentColor = source["accentColor"];
	        this.strokePx = source["strokePx"];
	        this.timingOffsetMs = source["timingOffsetMs"];
	        this.animationStyle = source["animationStyle"];
	    }
	}
	export class SheetTile {
	    index: number;
	    timeSec: number;
	
	    static createFrom(source: any = {}) {
	        return new SheetTile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.timeSec = source["timeSec"];
	    }
	}
	export class ContactSheet {
	    kind: string;
	    path: string;
	    startSec: number;
	    endSec: number;
	    cols: number;
	    rows: number;
	    tiles: SheetTile[];
	
	    static createFrom(source: any = {}) {
	        return new ContactSheet(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.path = source["path"];
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.cols = source["cols"];
	        this.rows = source["rows"];
	        this.tiles = this.convertValues(source["tiles"], SheetTile);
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
	export class IntelSegment {
	    startSec: number;
	    endSec: number;
	    text: string;
	    words?: clips.WordTiming[];
	
	    static createFrom(source: any = {}) {
	        return new IntelSegment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.text = source["text"];
	        this.words = this.convertValues(source["words"], clips.WordTiming);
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
	export class TimeRange {
	    startSec: number;
	    endSec: number;
	    durationSec: number;
	
	    static createFrom(source: any = {}) {
	        return new TimeRange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.durationSec = source["durationSec"];
	    }
	}
	export class IntelCacheKey {
	    sourcePath: string;
	    fileSize: number;
	    modTimeUnix: number;
	
	    static createFrom(source: any = {}) {
	        return new IntelCacheKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sourcePath = source["sourcePath"];
	        this.fileSize = source["fileSize"];
	        this.modTimeUnix = source["modTimeUnix"];
	    }
	}
	export class ClipIntel {
	    clipId: string;
	    cacheKey: IntelCacheKey;
	    durationSec: number;
	    width: number;
	    height: number;
	    fps: number;
	    hasAudio: boolean;
	    silences?: TimeRange[];
	    audioPeaks?: AudioPeak[];
	    sceneCuts?: number[];
	    segments?: IntelSegment[];
	    contactSheets?: ContactSheet[];
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new ClipIntel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clipId = source["clipId"];
	        this.cacheKey = this.convertValues(source["cacheKey"], IntelCacheKey);
	        this.durationSec = source["durationSec"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.fps = source["fps"];
	        this.hasAudio = source["hasAudio"];
	        this.silences = this.convertValues(source["silences"], TimeRange);
	        this.audioPeaks = this.convertValues(source["audioPeaks"], AudioPeak);
	        this.sceneCuts = source["sceneCuts"];
	        this.segments = this.convertValues(source["segments"], IntelSegment);
	        this.contactSheets = this.convertValues(source["contactSheets"], ContactSheet);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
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
	export class ClipItem {
	    id: string;
	    sourcePath: string;
	    sourceOrigin: string;
	    label: string;
	    trimStartSec: number;
	    trimEndSec: number;
	    durationSec: number;
	    transcript: string;
	    framingPreset: string;
	    width?: number;
	    height?: number;
	    fps?: number;
	    hasAudio?: boolean;
	    intelStatus?: string;
	
	    static createFrom(source: any = {}) {
	        return new ClipItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.sourcePath = source["sourcePath"];
	        this.sourceOrigin = source["sourceOrigin"];
	        this.label = source["label"];
	        this.trimStartSec = source["trimStartSec"];
	        this.trimEndSec = source["trimEndSec"];
	        this.durationSec = source["durationSec"];
	        this.transcript = source["transcript"];
	        this.framingPreset = source["framingPreset"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.fps = source["fps"];
	        this.hasAudio = source["hasAudio"];
	        this.intelStatus = source["intelStatus"];
	    }
	}
	
	export class DraftStatus {
	    driftPath?: string;
	    // Go type: time
	    driftModTime?: any;
	    draftPath?: string;
	    // Go type: time
	    draftModTime?: any;
	    stale: boolean;
	    editedManually: boolean;
	    reason?: string;
	
	    static createFrom(source: any = {}) {
	        return new DraftStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driftPath = source["driftPath"];
	        this.driftModTime = this.convertValues(source["driftModTime"], null);
	        this.draftPath = source["draftPath"];
	        this.draftModTime = this.convertValues(source["draftModTime"], null);
	        this.stale = source["stale"];
	        this.editedManually = source["editedManually"];
	        this.reason = source["reason"];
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
	export class DriftStatus {
	    installed: boolean;
	    binaryPath?: string;
	    source?: string;
	    version?: string;
	    codecs?: string[];
	    preferredCodec?: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new DriftStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.installed = source["installed"];
	        this.binaryPath = source["binaryPath"];
	        this.source = source["source"];
	        this.version = source["version"];
	        this.codecs = source["codecs"];
	        this.preferredCodec = source["preferredCodec"];
	        this.detail = source["detail"];
	    }
	}
	export class EditScope {
	    cuts: boolean;
	    captions: boolean;
	    comments: boolean;
	    memes: boolean;
	    zooms: boolean;
	    sfx: boolean;
	    bgm: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EditScope(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cuts = source["cuts"];
	        this.captions = source["captions"];
	        this.comments = source["comments"];
	        this.memes = source["memes"];
	        this.zooms = source["zooms"];
	        this.sfx = source["sfx"];
	        this.bgm = source["bgm"];
	    }
	}
	export class ExportDefaults {
	    defaultOutputPath: string;
	    hasDraft: boolean;
	    draftPath?: string;
	    draftSizeBytes?: number;
	    hasDriftProject: boolean;
	    driftPath?: string;
	    editedManually: boolean;
	    preferredCodec?: string;
	    hasCaptions: boolean;
	    canExport: boolean;
	    disabledReason?: string;
	    aspect: string;
	    clipCount: number;
	
	    static createFrom(source: any = {}) {
	        return new ExportDefaults(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.defaultOutputPath = source["defaultOutputPath"];
	        this.hasDraft = source["hasDraft"];
	        this.draftPath = source["draftPath"];
	        this.draftSizeBytes = source["draftSizeBytes"];
	        this.hasDriftProject = source["hasDriftProject"];
	        this.driftPath = source["driftPath"];
	        this.editedManually = source["editedManually"];
	        this.preferredCodec = source["preferredCodec"];
	        this.hasCaptions = source["hasCaptions"];
	        this.canExport = source["canExport"];
	        this.disabledReason = source["disabledReason"];
	        this.aspect = source["aspect"];
	        this.clipCount = source["clipCount"];
	    }
	}
	export class ExportOptions {
	    engine: string;
	    version: number;
	    outputPath: string;
	    preset: string;
	    quality: string;
	    exportSrt: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExportOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.engine = source["engine"];
	        this.version = source["version"];
	        this.outputPath = source["outputPath"];
	        this.preset = source["preset"];
	        this.quality = source["quality"];
	        this.exportSrt = source["exportSrt"];
	    }
	}
	export class ExportResult {
	    outputPath: string;
	    fileSizeBytes: number;
	    width: number;
	    height: number;
	    fps: number;
	    preset: string;
	    quality: string;
	    srtPath?: string;
	    srtLineCount?: number;
	    engine: string;
	
	    static createFrom(source: any = {}) {
	        return new ExportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outputPath = source["outputPath"];
	        this.fileSizeBytes = source["fileSizeBytes"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.fps = source["fps"];
	        this.preset = source["preset"];
	        this.quality = source["quality"];
	        this.srtPath = source["srtPath"];
	        this.srtLineCount = source["srtLineCount"];
	        this.engine = source["engine"];
	    }
	}
	export class FreeArchiveTrack {
	    id: string;
	    title: string;
	    artist: string;
	    filename: string;
	    mp3Url: string;
	    feel?: string;
	    genre?: string;
	    instruments?: string;
	    description?: string;
	    bpm?: number;
	    durationSec?: number;
	    license: string;
	    attributionText: string;
	
	    static createFrom(source: any = {}) {
	        return new FreeArchiveTrack(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.artist = source["artist"];
	        this.filename = source["filename"];
	        this.mp3Url = source["mp3Url"];
	        this.feel = source["feel"];
	        this.genre = source["genre"];
	        this.instruments = source["instruments"];
	        this.description = source["description"];
	        this.bpm = source["bpm"];
	        this.durationSec = source["durationSec"];
	        this.license = source["license"];
	        this.attributionText = source["attributionText"];
	    }
	}
	
	
	export class LearningEntry {
	    // Go type: time
	    ts: any;
	    project: string;
	    origin: string;
	    vibe: string;
	    beat: string;
	    kind: string;
	    asset?: string;
	    action: string;
	    swappedFrom?: string;
	    retentionDeltaPct?: number;
	
	    static createFrom(source: any = {}) {
	        return new LearningEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ts = this.convertValues(source["ts"], null);
	        this.project = source["project"];
	        this.origin = source["origin"];
	        this.vibe = source["vibe"];
	        this.beat = source["beat"];
	        this.kind = source["kind"];
	        this.asset = source["asset"];
	        this.action = source["action"];
	        this.swappedFrom = source["swappedFrom"];
	        this.retentionDeltaPct = source["retentionDeltaPct"];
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
	export class Note {
	    id: string;
	    clipId?: string;
	    timestampSec: number;
	    durationSec?: number;
	    author: string;
	    kind: string;
	    label?: string;
	    text: string;
	    assetPath?: string;
	    placement?: string;
	    scalePct?: number;
	    effect?: string;
	    removeBg?: boolean;
	    origin?: string;
	    locked?: boolean;
	    zoomScale?: number;
	    volume?: number;
	    muted?: boolean;
	    reason?: string;
	    suggestedQuery?: string;
	    resolved: boolean;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Note(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.clipId = source["clipId"];
	        this.timestampSec = source["timestampSec"];
	        this.durationSec = source["durationSec"];
	        this.author = source["author"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.text = source["text"];
	        this.assetPath = source["assetPath"];
	        this.placement = source["placement"];
	        this.scalePct = source["scalePct"];
	        this.effect = source["effect"];
	        this.removeBg = source["removeBg"];
	        this.origin = source["origin"];
	        this.locked = source["locked"];
	        this.zoomScale = source["zoomScale"];
	        this.volume = source["volume"];
	        this.muted = source["muted"];
	        this.reason = source["reason"];
	        this.suggestedQuery = source["suggestedQuery"];
	        this.resolved = source["resolved"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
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
	export class VersionRecord {
	    version: number;
	    driftFile?: string;
	    draftMp4: string;
	    summary: string;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new VersionRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.driftFile = source["driftFile"];
	        this.draftMp4 = source["draftMp4"];
	        this.summary = source["summary"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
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
	export class StyleImport {
	    profileId: string;
	    label: string;
	    borrow: string[];
	    weight: number;
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new StyleImport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profileId = source["profileId"];
	        this.label = source["label"];
	        this.borrow = source["borrow"];
	        this.weight = source["weight"];
	        this.note = source["note"];
	    }
	}
	export class StyleMix {
	    base: string;
	    imports?: StyleImport[];
	
	    static createFrom(source: any = {}) {
	        return new StyleMix(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.base = source["base"];
	        this.imports = this.convertValues(source["imports"], StyleImport);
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
	export class Scene {
	    id: string;
	    title: string;
	    clips: ClipItem[];
	
	    static createFrom(source: any = {}) {
	        return new Scene(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.clips = this.convertValues(source["clips"], ClipItem);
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
	export class Project {
	    id: string;
	    title: string;
	    slug: string;
	    format: string;
	    brief: string;
	    vibe: string;
	    scope?: EditScope;
	    captionBaseline?: CaptionBaseline;
	    keepRanges?: TimeRange[];
	    scenes: Scene[];
	    styleMix: StyleMix;
	    activeVersion: number;
	    versions: VersionRecord[];
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.slug = source["slug"];
	        this.format = source["format"];
	        this.brief = source["brief"];
	        this.vibe = source["vibe"];
	        this.scope = this.convertValues(source["scope"], EditScope);
	        this.captionBaseline = this.convertValues(source["captionBaseline"], CaptionBaseline);
	        this.keepRanges = this.convertValues(source["keepRanges"], TimeRange);
	        this.scenes = this.convertValues(source["scenes"], Scene);
	        this.styleMix = this.convertValues(source["styleMix"], StyleMix);
	        this.activeVersion = source["activeVersion"];
	        this.versions = this.convertValues(source["versions"], VersionRecord);
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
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
	export class SafeZone {
	    topPct: number;
	    bottomPct: number;
	    rightPct: number;
	
	    static createFrom(source: any = {}) {
	        return new SafeZone(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.topPct = source["topPct"];
	        this.bottomPct = source["bottomPct"];
	        this.rightPct = source["rightPct"];
	    }
	}
	
	
	export class StyleConstants {
	    aspectRatio: string;
	    framingPreset: string;
	    safeZone: SafeZone;
	    captions: CaptionStyle;
	    audio: AudioDefaults;
	
	    static createFrom(source: any = {}) {
	        return new StyleConstants(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.aspectRatio = source["aspectRatio"];
	        this.framingPreset = source["framingPreset"];
	        this.safeZone = this.convertValues(source["safeZone"], SafeZone);
	        this.captions = this.convertValues(source["captions"], CaptionStyle);
	        this.audio = this.convertValues(source["audio"], AudioDefaults);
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
	
	
	export class StylePacing {
	    targetDurationSec: number[];
	    avgCutIntervalSec: number;
	    deadAirCutMs: number;
	    preserveAwkwardSilence: boolean;
	    hookPattern: string;
	    endingStyle?: string;
	    humorLevel?: number;
	
	    static createFrom(source: any = {}) {
	        return new StylePacing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetDurationSec = source["targetDurationSec"];
	        this.avgCutIntervalSec = source["avgCutIntervalSec"];
	        this.deadAirCutMs = source["deadAirCutMs"];
	        this.preserveAwkwardSilence = source["preserveAwkwardSilence"];
	        this.hookPattern = source["hookPattern"];
	        this.endingStyle = source["endingStyle"];
	        this.humorLevel = source["humorLevel"];
	    }
	}
	export class VibePreset {
	    memeStyle: string;
	    sfxIntensity: string;
	    captionBurst: string;
	
	    static createFrom(source: any = {}) {
	        return new VibePreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.memeStyle = source["memeStyle"];
	        this.sfxIntensity = source["sfxIntensity"];
	        this.captionBurst = source["captionBurst"];
	    }
	}
	export class StyleProfile {
	    version: number;
	    id: string;
	    source: string;
	    label: string;
	    sourceUrls?: string[];
	    // Go type: time
	    updatedAt: any;
	    constants: StyleConstants;
	    pacing: StylePacing;
	    vibeRules?: Record<string, VibePreset>;
	
	    static createFrom(source: any = {}) {
	        return new StyleProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.id = source["id"];
	        this.source = source["source"];
	        this.label = source["label"];
	        this.sourceUrls = source["sourceUrls"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	        this.constants = this.convertValues(source["constants"], StyleConstants);
	        this.pacing = this.convertValues(source["pacing"], StylePacing);
	        this.vibeRules = this.convertValues(source["vibeRules"], VibePreset, true);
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
	
	export class VaultAsset {
	    relPath: string;
	    localPath: string;
	    category: string;
	    kind: string;
	    sizeBytes: number;
	    modTimeUnix: number;
	    durationSec?: number;
	    width?: number;
	    height?: number;
	    hasAudio?: boolean;
	    hasAlpha?: boolean;
	    hasTransparentBg?: boolean;
	    cutoutPath?: string;
	    thumbPath?: string;
	    meaning?: string;
	    bestUsedWhen?: string;
	    tags?: string[];
	    peakOffsetSec?: number;
	    recommendedDelivery?: string;
	
	    static createFrom(source: any = {}) {
	        return new VaultAsset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relPath = source["relPath"];
	        this.localPath = source["localPath"];
	        this.category = source["category"];
	        this.kind = source["kind"];
	        this.sizeBytes = source["sizeBytes"];
	        this.modTimeUnix = source["modTimeUnix"];
	        this.durationSec = source["durationSec"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.hasAudio = source["hasAudio"];
	        this.hasAlpha = source["hasAlpha"];
	        this.hasTransparentBg = source["hasTransparentBg"];
	        this.cutoutPath = source["cutoutPath"];
	        this.thumbPath = source["thumbPath"];
	        this.meaning = source["meaning"];
	        this.bestUsedWhen = source["bestUsedWhen"];
	        this.tags = source["tags"];
	        this.peakOffsetSec = source["peakOffsetSec"];
	        this.recommendedDelivery = source["recommendedDelivery"];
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
	    notes: notes.ScanState;
	    clips: clips.ScanState;
	    clipDownloads: clips.DownloadState;
	    whisper: clips.WhisperStatus;
	    skillsSync: skillsync.ScanState;
	    update: updater.UpdateInfo;
	    tasks: tasks.Task[];
	    pipeline: pipeline.Snapshot;
	    studioWorkflows: studio.WorkflowPreset[];
	    studioSessions: studio.Session[];
	    studioPermissions?: string[];
	    skillStudio: skillstudio.StudioState;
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
	        this.notes = this.convertValues(source["notes"], notes.ScanState);
	        this.clips = this.convertValues(source["clips"], clips.ScanState);
	        this.clipDownloads = this.convertValues(source["clipDownloads"], clips.DownloadState);
	        this.whisper = this.convertValues(source["whisper"], clips.WhisperStatus);
	        this.skillsSync = this.convertValues(source["skillsSync"], skillsync.ScanState);
	        this.update = this.convertValues(source["update"], updater.UpdateInfo);
	        this.tasks = this.convertValues(source["tasks"], tasks.Task);
	        this.pipeline = this.convertValues(source["pipeline"], pipeline.Snapshot);
	        this.studioWorkflows = this.convertValues(source["studioWorkflows"], studio.WorkflowPreset);
	        this.studioSessions = this.convertValues(source["studioSessions"], studio.Session);
	        this.studioPermissions = source["studioPermissions"];
	        this.skillStudio = this.convertValues(source["skillStudio"], skillstudio.StudioState);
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
	
	export class EditorBGMSuggestion {
	    id: string;
	    title: string;
	    artist?: string;
	    source: string;
	    assetPath?: string;
	    previewUrl?: string;
	    downloadUrl?: string;
	    license?: string;
	    attributionText?: string;
	    durationSec?: number;
	    mood?: string;
	    reason?: string;
	    startOffsetSec?: number;
	    volumeDb?: number;
	    searchQuery?: string;
	
	    static createFrom(source: any = {}) {
	        return new EditorBGMSuggestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.artist = source["artist"];
	        this.source = source["source"];
	        this.assetPath = source["assetPath"];
	        this.previewUrl = source["previewUrl"];
	        this.downloadUrl = source["downloadUrl"];
	        this.license = source["license"];
	        this.attributionText = source["attributionText"];
	        this.durationSec = source["durationSec"];
	        this.mood = source["mood"];
	        this.reason = source["reason"];
	        this.startOffsetSec = source["startOffsetSec"];
	        this.volumeDb = source["volumeDb"];
	        this.searchQuery = source["searchQuery"];
	    }
	}
	export class EditorDirectorState {
	    understanding?: string;
	    doing?: string;
	    next?: string;
	    bgmRecommendation?: string;
	
	    static createFrom(source: any = {}) {
	        return new EditorDirectorState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.understanding = source["understanding"];
	        this.doing = source["doing"];
	        this.next = source["next"];
	        this.bgmRecommendation = source["bgmRecommendation"];
	    }
	}
	export class EditorCueSuggestion {
	    id: string;
	    kind: string;
	    title: string;
	    assetPath?: string;
	    timestampSec: number;
	    durationSec?: number;
	    placement?: string;
	    reason?: string;
	    suggestedQuery?: string;
	
	    static createFrom(source: any = {}) {
	        return new EditorCueSuggestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.assetPath = source["assetPath"];
	        this.timestampSec = source["timestampSec"];
	        this.durationSec = source["durationSec"];
	        this.placement = source["placement"];
	        this.reason = source["reason"];
	        this.suggestedQuery = source["suggestedQuery"];
	    }
	}
	export class EditorChatOption {
	    id: string;
	    label: string;
	    value: string;
	    kind: string;
	    recommended?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EditorChatOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.value = source["value"];
	        this.kind = source["kind"];
	        this.recommended = source["recommended"];
	    }
	}
	export class EditorChatMessage {
	    id: string;
	    role: string;
	    text: string;
	    options?: EditorChatOption[];
	    bgmSuggestions?: EditorBGMSuggestion[];
	    cueSuggestions?: EditorCueSuggestion[];
	    timestamp: string;
	    tag?: string;
	
	    static createFrom(source: any = {}) {
	        return new EditorChatMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.role = source["role"];
	        this.text = source["text"];
	        this.options = this.convertValues(source["options"], EditorChatOption);
	        this.bgmSuggestions = this.convertValues(source["bgmSuggestions"], EditorBGMSuggestion);
	        this.cueSuggestions = this.convertValues(source["cueSuggestions"], EditorCueSuggestion);
	        this.timestamp = source["timestamp"];
	        this.tag = source["tag"];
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
	export class EditorBriefTurnResult {
	    messages: EditorChatMessage[];
	    project: editor.Project;
	    notes?: editor.Note[];
	    renderedUrl?: string;
	    taskId?: string;
	    pulse: EditorDirectorState;
	
	    static createFrom(source: any = {}) {
	        return new EditorBriefTurnResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.messages = this.convertValues(source["messages"], EditorChatMessage);
	        this.project = this.convertValues(source["project"], editor.Project);
	        this.notes = this.convertValues(source["notes"], editor.Note);
	        this.renderedUrl = source["renderedUrl"];
	        this.taskId = source["taskId"];
	        this.pulse = this.convertValues(source["pulse"], EditorDirectorState);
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
	
	
	
	
	export class EditorImportableClip {
	    id: string;
	    title: string;
	    videoId: string;
	    startSec: number;
	    endSec: number;
	    durationSec: number;
	    reason?: string;
	    videoFileName?: string;
	    localPath?: string;
	    localExists: boolean;
	    sizeBytes?: number;
	    captionStatus?: string;
	    captionCount: number;
	    lines?: clips.CaptionLine[];
	
	    static createFrom(source: any = {}) {
	        return new EditorImportableClip(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.videoId = source["videoId"];
	        this.startSec = source["startSec"];
	        this.endSec = source["endSec"];
	        this.durationSec = source["durationSec"];
	        this.reason = source["reason"];
	        this.videoFileName = source["videoFileName"];
	        this.localPath = source["localPath"];
	        this.localExists = source["localExists"];
	        this.sizeBytes = source["sizeBytes"];
	        this.captionStatus = source["captionStatus"];
	        this.captionCount = source["captionCount"];
	        this.lines = this.convertValues(source["lines"], clips.CaptionLine);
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
	export class EditorLiveContext {
	    playheadSec?: number;
	    durationSec?: number;
	    selectedTimelineClipId?: string;
	
	    static createFrom(source: any = {}) {
	        return new EditorLiveContext(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.playheadSec = source["playheadSec"];
	        this.durationSec = source["durationSec"];
	        this.selectedTimelineClipId = source["selectedTimelineClipId"];
	    }
	}
	export class EnqueueStandaloneResult {
	    state: clips.DownloadState;
	    errors?: string[];
	
	    static createFrom(source: any = {}) {
	        return new EnqueueStandaloneResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], clips.DownloadState);
	        this.errors = source["errors"];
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

export namespace notes {
	
	export class CopyBlock {
	    label: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new CopyBlock(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.value = source["value"];
	    }
	}
	export class NoteImage {
	    fileName: string;
	    localPath?: string;
	    previewUrl?: string;
	    sizeBytes: number;
	    modifiedAt?: string;
	    driveFileId?: string;
	    localExists: boolean;
	    driveExists: boolean;
	    status: string;
	    isCover: boolean;
	
	    static createFrom(source: any = {}) {
	        return new NoteImage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fileName = source["fileName"];
	        this.localPath = source["localPath"];
	        this.previewUrl = source["previewUrl"];
	        this.sizeBytes = source["sizeBytes"];
	        this.modifiedAt = source["modifiedAt"];
	        this.driveFileId = source["driveFileId"];
	        this.localExists = source["localExists"];
	        this.driveExists = source["driveExists"];
	        this.status = source["status"];
	        this.isCover = source["isCover"];
	    }
	}
	export class NoteCard {
	    id: string;
	    section: string;
	    folderName: string;
	    localDir?: string;
	    noteFilePath?: string;
	    driveFolderId?: string;
	    driveUrl?: string;
	    title: string;
	    context?: string;
	    status: string;
	    dateTime: string;
	    createdAt?: string;
	    updatedAt?: string;
	    coverImage?: string;
	    coverUrl?: string;
	    images?: NoteImage[];
	    bodyMarkdown: string;
	    snippet?: string;
	    copyBlocks?: CopyBlock[];
	    sessionId?: string;
	    pin: string;
	    effectivePin: string;
	    inheritedFrom?: string;
	    syncStatus: string;
	    outOfSyncFiles: number;
	    hasLocal: boolean;
	    hasDrive: boolean;
	
	    static createFrom(source: any = {}) {
	        return new NoteCard(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.section = source["section"];
	        this.folderName = source["folderName"];
	        this.localDir = source["localDir"];
	        this.noteFilePath = source["noteFilePath"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveUrl = source["driveUrl"];
	        this.title = source["title"];
	        this.context = source["context"];
	        this.status = source["status"];
	        this.dateTime = source["dateTime"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.coverImage = source["coverImage"];
	        this.coverUrl = source["coverUrl"];
	        this.images = this.convertValues(source["images"], NoteImage);
	        this.bodyMarkdown = source["bodyMarkdown"];
	        this.snippet = source["snippet"];
	        this.copyBlocks = this.convertValues(source["copyBlocks"], CopyBlock);
	        this.sessionId = source["sessionId"];
	        this.pin = source["pin"];
	        this.effectivePin = source["effectivePin"];
	        this.inheritedFrom = source["inheritedFrom"];
	        this.syncStatus = source["syncStatus"];
	        this.outOfSyncFiles = source["outOfSyncFiles"];
	        this.hasLocal = source["hasLocal"];
	        this.hasDrive = source["hasDrive"];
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
	export class NoteSection {
	    name: string;
	    displayName: string;
	    isDefault: boolean;
	    localExists: boolean;
	    driveFolderId?: string;
	    driveUrl?: string;
	    pin: string;
	    noteCount: number;
	    outOfSyncCount: number;
	
	    static createFrom(source: any = {}) {
	        return new NoteSection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.isDefault = source["isDefault"];
	        this.localExists = source["localExists"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveUrl = source["driveUrl"];
	        this.pin = source["pin"];
	        this.noteCount = source["noteCount"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	    }
	}
	export class ScanState {
	    localDir: string;
	    localExists: boolean;
	    driveFolderId?: string;
	    driveFolderName?: string;
	    driveConnected: boolean;
	    driveUrl?: string;
	    scannedAt: string;
	    lastSyncedAt?: string;
	    sections: NoteSection[];
	    notes: NoteCard[];
	    totalNotes: number;
	    usedCount: number;
	    outOfSyncCount: number;
	    localOnlyCount: number;
	    driveOnlyCount: number;
	    modifiedCount: number;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new ScanState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.localDir = source["localDir"];
	        this.localExists = source["localExists"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveFolderName = source["driveFolderName"];
	        this.driveConnected = source["driveConnected"];
	        this.driveUrl = source["driveUrl"];
	        this.scannedAt = source["scannedAt"];
	        this.lastSyncedAt = source["lastSyncedAt"];
	        this.sections = this.convertValues(source["sections"], NoteSection);
	        this.notes = this.convertValues(source["notes"], NoteCard);
	        this.totalNotes = source["totalNotes"];
	        this.usedCount = source["usedCount"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	        this.localOnlyCount = source["localOnlyCount"];
	        this.driveOnlyCount = source["driveOnlyCount"];
	        this.modifiedCount = source["modifiedCount"];
	        this.error = source["error"];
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
	    action: string;
	    succeeded: number;
	    skipped: number;
	    failed: number;
	    message: string;
	    details?: string[];
	    state: ScanState;
	
	    static createFrom(source: any = {}) {
	        return new ActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.succeeded = source["succeeded"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	        this.message = source["message"];
	        this.details = source["details"];
	        this.state = this.convertValues(source["state"], ScanState);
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
	
	export class CreateNoteRequest {
	    section: string;
	    title: string;
	    context?: string;
	    status?: string;
	    bodyMarkdown?: string;
	    sessionId?: string;
	    dateTime?: string;
	    attachImagePaths?: string[];
	
	    static createFrom(source: any = {}) {
	        return new CreateNoteRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.section = source["section"];
	        this.title = source["title"];
	        this.context = source["context"];
	        this.status = source["status"];
	        this.bodyMarkdown = source["bodyMarkdown"];
	        this.sessionId = source["sessionId"];
	        this.dateTime = source["dateTime"];
	        this.attachImagePaths = source["attachImagePaths"];
	    }
	}
	
	
	
	export class SaveNoteRequest {
	    id: string;
	    title: string;
	    context?: string;
	    status: string;
	    coverImage?: string;
	    bodyMarkdown: string;
	    sessionId?: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveNoteRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.context = source["context"];
	        this.status = source["status"];
	        this.coverImage = source["coverImage"];
	        this.bodyMarkdown = source["bodyMarkdown"];
	        this.sessionId = source["sessionId"];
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
	    pushLocalCount: number;
	    pullDriveCount: number;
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
	        this.pushLocalCount = source["pushLocalCount"];
	        this.pullDriveCount = source["pullDriveCount"];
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

export namespace skillstudio {
	
	export class AuthorDraft {
	    slug: string;
	    name: string;
	    description: string;
	    recommendedLayoutId: string;
	    layoutRationale: string;
	    badge?: string;
	    starterPrompt?: string;
	    starterPlaceholder?: string;
	    starterOptions?: store.CustomWorkflowOption[];
	    phases?: store.CustomWorkflowPhase[];
	    markdown: string;
	    summary: string;
	
	    static createFrom(source: any = {}) {
	        return new AuthorDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slug = source["slug"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.recommendedLayoutId = source["recommendedLayoutId"];
	        this.layoutRationale = source["layoutRationale"];
	        this.badge = source["badge"];
	        this.starterPrompt = source["starterPrompt"];
	        this.starterPlaceholder = source["starterPlaceholder"];
	        this.starterOptions = this.convertValues(source["starterOptions"], store.CustomWorkflowOption);
	        this.phases = this.convertValues(source["phases"], store.CustomWorkflowPhase);
	        this.markdown = source["markdown"];
	        this.summary = source["summary"];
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
	export class AuthorRequest {
	    skillKey?: string;
	    goalPrompt: string;
	    currentMarkdown?: string;
	    preferredLayoutId?: string;
	
	    static createFrom(source: any = {}) {
	        return new AuthorRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skillKey = source["skillKey"];
	        this.goalPrompt = source["goalPrompt"];
	        this.currentMarkdown = source["currentMarkdown"];
	        this.preferredLayoutId = source["preferredLayoutId"];
	    }
	}
	export class SessionFinding {
	    sessionId: string;
	    sessionTitle: string;
	    signalType: string;
	    evidence: string;
	    recommendation: string;
	
	    static createFrom(source: any = {}) {
	        return new SessionFinding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.sessionTitle = source["sessionTitle"];
	        this.signalType = source["signalType"];
	        this.evidence = source["evidence"];
	        this.recommendation = source["recommendation"];
	    }
	}
	export class SkillRecommendation {
	    id: string;
	    title: string;
	    rationale: string;
	    suggestedAction: string;
	    targetSkillKey?: string;
	    draftPrompt: string;
	
	    static createFrom(source: any = {}) {
	        return new SkillRecommendation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.rationale = source["rationale"];
	        this.suggestedAction = source["suggestedAction"];
	        this.targetSkillKey = source["targetSkillKey"];
	        this.draftPrompt = source["draftPrompt"];
	    }
	}
	export class ConvoMessage {
	    id: string;
	    role: string;
	    mode: string;
	    text: string;
	    timestamp: string;
	    recommendations?: SkillRecommendation[];
	    sessionFindings?: SessionFinding[];
	    draft?: AuthorDraft;
	    draftApplied?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConvoMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.role = source["role"];
	        this.mode = source["mode"];
	        this.text = source["text"];
	        this.timestamp = source["timestamp"];
	        this.recommendations = this.convertValues(source["recommendations"], SkillRecommendation);
	        this.sessionFindings = this.convertValues(source["sessionFindings"], SessionFinding);
	        this.draft = this.convertValues(source["draft"], AuthorDraft);
	        this.draftApplied = source["draftApplied"];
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
	export class ConvoRequest {
	    threadKey: string;
	    skillKey?: string;
	    mode: string;
	    message: string;
	    currentMarkdown?: string;
	    preferredLayoutId?: string;
	
	    static createFrom(source: any = {}) {
	        return new ConvoRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadKey = source["threadKey"];
	        this.skillKey = source["skillKey"];
	        this.mode = source["mode"];
	        this.message = source["message"];
	        this.currentMarkdown = source["currentMarkdown"];
	        this.preferredLayoutId = source["preferredLayoutId"];
	    }
	}
	export class ConvoThread {
	    threadKey: string;
	    skillKey?: string;
	    headConversationId?: string;
	    messages: ConvoMessage[];
	    updatedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new ConvoThread(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.threadKey = source["threadKey"];
	        this.skillKey = source["skillKey"];
	        this.headConversationId = source["headConversationId"];
	        this.messages = this.convertValues(source["messages"], ConvoMessage);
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
	export class SaveSkillRequest {
	    key?: string;
	    kind: string;
	    slug: string;
	    name: string;
	    description: string;
	    badge?: string;
	    layoutId: string;
	    starterPrompt?: string;
	    starterPlaceholder?: string;
	    starterOptions?: store.CustomWorkflowOption[];
	    phases?: store.CustomWorkflowPhase[];
	    markdown: string;
	    syncToAgent: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SaveSkillRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.kind = source["kind"];
	        this.slug = source["slug"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.badge = source["badge"];
	        this.layoutId = source["layoutId"];
	        this.starterPrompt = source["starterPrompt"];
	        this.starterPlaceholder = source["starterPlaceholder"];
	        this.starterOptions = this.convertValues(source["starterOptions"], store.CustomWorkflowOption);
	        this.phases = this.convertValues(source["phases"], store.CustomWorkflowPhase);
	        this.markdown = source["markdown"];
	        this.syncToAgent = source["syncToAgent"];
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
	export class SkillRecord {
	    key: string;
	    kind: string;
	    slug: string;
	    name: string;
	    description: string;
	    filePath: string;
	    agentDirName?: string;
	    agentInstalledPath?: string;
	    agentSynced: boolean;
	    isCustomized: boolean;
	    markdown: string;
	    builtinDefaultMarkdown?: string;
	    sessionCount: number;
	    workflow?: store.CustomWorkflowSpec;
	
	    static createFrom(source: any = {}) {
	        return new SkillRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.kind = source["kind"];
	        this.slug = source["slug"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.filePath = source["filePath"];
	        this.agentDirName = source["agentDirName"];
	        this.agentInstalledPath = source["agentInstalledPath"];
	        this.agentSynced = source["agentSynced"];
	        this.isCustomized = source["isCustomized"];
	        this.markdown = source["markdown"];
	        this.builtinDefaultMarkdown = source["builtinDefaultMarkdown"];
	        this.sessionCount = source["sessionCount"];
	        this.workflow = this.convertValues(source["workflow"], store.CustomWorkflowSpec);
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
	export class StudioState {
	    layouts: studio.AILayoutSpec[];
	    skills: SkillRecord[];
	    threads?: Record<string, ConvoThread>;
	    totalStudioSessions: number;
	    agentSkillsRoot?: string;
	
	    static createFrom(source: any = {}) {
	        return new StudioState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.layouts = this.convertValues(source["layouts"], studio.AILayoutSpec);
	        this.skills = this.convertValues(source["skills"], SkillRecord);
	        this.threads = this.convertValues(source["threads"], ConvoThread, true);
	        this.totalStudioSessions = source["totalStudioSessions"];
	        this.agentSkillsRoot = source["agentSkillsRoot"];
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
	export class SaveSkillResult {
	    state: StudioState;
	    savedKey: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveSkillResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], StudioState);
	        this.savedKey = source["savedKey"];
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

export namespace skillsync {
	
	export class ConflictItem {
	    key: string;
	    skillKey: string;
	    relPath: string;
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
	        this.skillKey = source["skillKey"];
	        this.relPath = source["relPath"];
	        this.fileName = source["fileName"];
	        this.localSizeBytes = source["localSizeBytes"];
	        this.driveSizeBytes = source["driveSizeBytes"];
	        this.driveFileId = source["driveFileId"];
	        this.reason = source["reason"];
	    }
	}
	export class SkillFileItem {
	    key: string;
	    skillKey: string;
	    relPath: string;
	    fileName: string;
	    previewKind: string;
	    mimeType: string;
	    localPath?: string;
	    localExists: boolean;
	    driveExists: boolean;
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
	
	    static createFrom(source: any = {}) {
	        return new SkillFileItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.skillKey = source["skillKey"];
	        this.relPath = source["relPath"];
	        this.fileName = source["fileName"];
	        this.previewKind = source["previewKind"];
	        this.mimeType = source["mimeType"];
	        this.localPath = source["localPath"];
	        this.localExists = source["localExists"];
	        this.driveExists = source["driveExists"];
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
	    }
	}
	export class CustomDependency {
	    id: string;
	    name: string;
	    localPath: string;
	    driveRelPath: string;
	    kind: string;
	    restoreTarget?: string;
	    notes?: string;
	    skillKeys?: string[];
	    localExists: boolean;
	    driveExists: boolean;
	    localBytes: number;
	    driveBytes: number;
	    fileCount: number;
	    driveFolderId?: string;
	    driveUrl?: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new CustomDependency(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.localPath = source["localPath"];
	        this.driveRelPath = source["driveRelPath"];
	        this.kind = source["kind"];
	        this.restoreTarget = source["restoreTarget"];
	        this.notes = source["notes"];
	        this.skillKeys = source["skillKeys"];
	        this.localExists = source["localExists"];
	        this.driveExists = source["driveExists"];
	        this.localBytes = source["localBytes"];
	        this.driveBytes = source["driveBytes"];
	        this.fileCount = source["fileCount"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveUrl = source["driveUrl"];
	        this.status = source["status"];
	    }
	}
	export class CLIDependency {
	    command: string;
	    required: boolean;
	    installed: boolean;
	    resolvedPath?: string;
	    installHint?: string;
	    notes?: string;
	
	    static createFrom(source: any = {}) {
	        return new CLIDependency(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.required = source["required"];
	        this.installed = source["installed"];
	        this.resolvedPath = source["resolvedPath"];
	        this.installHint = source["installHint"];
	        this.notes = source["notes"];
	    }
	}
	export class SkillEntry {
	    key: string;
	    sourceId: string;
	    sourceLabel: string;
	    agentType: string;
	    skillName: string;
	    description?: string;
	    summary?: string;
	    localDir?: string;
	    localExists: boolean;
	    driveFolderId?: string;
	    driveUrl?: string;
	    pin: string;
	    folderStatus: string;
	    outOfSyncCount: number;
	    localOnlyCount: number;
	    driveOnlyCount: number;
	    modifiedCount: number;
	    conflictCount: number;
	    syncedCount: number;
	    freeableLocalCount: number;
	    freeableLocalBytes: number;
	    freeableDriveCount: number;
	    freeableDriveBytes: number;
	    hasSkillMd: boolean;
	    cliDeps: CLIDependency[];
	    missingCliCount: number;
	    customDepIds?: string[];
	    customDeps?: CustomDependency[];
	    warnings?: string[];
	    analyzedAt?: string;
	    files: SkillFileItem[];
	
	    static createFrom(source: any = {}) {
	        return new SkillEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.sourceId = source["sourceId"];
	        this.sourceLabel = source["sourceLabel"];
	        this.agentType = source["agentType"];
	        this.skillName = source["skillName"];
	        this.description = source["description"];
	        this.summary = source["summary"];
	        this.localDir = source["localDir"];
	        this.localExists = source["localExists"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveUrl = source["driveUrl"];
	        this.pin = source["pin"];
	        this.folderStatus = source["folderStatus"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	        this.localOnlyCount = source["localOnlyCount"];
	        this.driveOnlyCount = source["driveOnlyCount"];
	        this.modifiedCount = source["modifiedCount"];
	        this.conflictCount = source["conflictCount"];
	        this.syncedCount = source["syncedCount"];
	        this.freeableLocalCount = source["freeableLocalCount"];
	        this.freeableLocalBytes = source["freeableLocalBytes"];
	        this.freeableDriveCount = source["freeableDriveCount"];
	        this.freeableDriveBytes = source["freeableDriveBytes"];
	        this.hasSkillMd = source["hasSkillMd"];
	        this.cliDeps = this.convertValues(source["cliDeps"], CLIDependency);
	        this.missingCliCount = source["missingCliCount"];
	        this.customDepIds = source["customDepIds"];
	        this.customDeps = this.convertValues(source["customDeps"], CustomDependency);
	        this.warnings = source["warnings"];
	        this.analyzedAt = source["analyzedAt"];
	        this.files = this.convertValues(source["files"], SkillFileItem);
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
	export class SkillSourceState {
	    id: string;
	    label: string;
	    agentType: string;
	    localDir: string;
	    localExists: boolean;
	    enabled: boolean;
	    builtIn: boolean;
	    driveFolderId?: string;
	    driveUrl?: string;
	    skillCount: number;
	    outOfSyncCount: number;
	
	    static createFrom(source: any = {}) {
	        return new SkillSourceState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.agentType = source["agentType"];
	        this.localDir = source["localDir"];
	        this.localExists = source["localExists"];
	        this.enabled = source["enabled"];
	        this.builtIn = source["builtIn"];
	        this.driveFolderId = source["driveFolderId"];
	        this.driveUrl = source["driveUrl"];
	        this.skillCount = source["skillCount"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	    }
	}
	export class Config {
	    driveFolderId: string;
	    driveFolderName: string;
	    pipelineRootId?: string;
	    includeEnv: boolean;
	    autoManifest: boolean;
	    sources: store.SkillSourceConfig[];
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driveFolderId = source["driveFolderId"];
	        this.driveFolderName = source["driveFolderName"];
	        this.pipelineRootId = source["pipelineRootId"];
	        this.includeEnv = source["includeEnv"];
	        this.autoManifest = source["autoManifest"];
	        this.sources = this.convertValues(source["sources"], store.SkillSourceConfig);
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
	    config: Config;
	    driveScanned: boolean;
	    driveRootWarning?: string;
	    driveFolderUrl?: string;
	    sources: SkillSourceState[];
	    skills: SkillEntry[];
	    customDeps: CustomDependency[];
	    totalSkillsCount: number;
	    pushLocalCount: number;
	    pullDriveCount: number;
	    outOfSyncCount: number;
	    syncedCount: number;
	    missingCliSkillsCount: number;
	    customDepsOutOfSync: number;
	    lastScannedAt?: string;
	    scanError?: string;
	
	    static createFrom(source: any = {}) {
	        return new ScanState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.config = this.convertValues(source["config"], Config);
	        this.driveScanned = source["driveScanned"];
	        this.driveRootWarning = source["driveRootWarning"];
	        this.driveFolderUrl = source["driveFolderUrl"];
	        this.sources = this.convertValues(source["sources"], SkillSourceState);
	        this.skills = this.convertValues(source["skills"], SkillEntry);
	        this.customDeps = this.convertValues(source["customDeps"], CustomDependency);
	        this.totalSkillsCount = source["totalSkillsCount"];
	        this.pushLocalCount = source["pushLocalCount"];
	        this.pullDriveCount = source["pullDriveCount"];
	        this.outOfSyncCount = source["outOfSyncCount"];
	        this.syncedCount = source["syncedCount"];
	        this.missingCliSkillsCount = source["missingCliSkillsCount"];
	        this.customDepsOutOfSync = source["customDepsOutOfSync"];
	        this.lastScannedAt = source["lastScannedAt"];
	        this.scanError = source["scanError"];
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
	export class AnalyzeResult {
	    state: ScanState;
	    analyzedCount: number;
	    summary?: string;
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new AnalyzeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], ScanState);
	        this.analyzedCount = source["analyzedCount"];
	        this.summary = source["summary"];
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
	
	
	
	
	export class ExecuteInstallRequest {
	    planId: string;
	    overwriteTarget: boolean;
	    selectedCustomDepIds: string[];
	    customDepTargets?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new ExecuteInstallRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.planId = source["planId"];
	        this.overwriteTarget = source["overwriteTarget"];
	        this.selectedCustomDepIds = source["selectedCustomDepIds"];
	        this.customDepTargets = source["customDepTargets"];
	    }
	}
	export class ExportResult {
	    skillKey: string;
	    outputPath: string;
	    fileCount: number;
	    sizeBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new ExportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skillKey = source["skillKey"];
	        this.outputPath = source["outputPath"];
	        this.fileCount = source["fileCount"];
	        this.sizeBytes = source["sizeBytes"];
	    }
	}
	export class InstallCustomDepChoice {
	    id: string;
	    name: string;
	    kind: string;
	    stagedPath?: string;
	    restoreTarget: string;
	    available: boolean;
	    selected: boolean;
	    targetExists: boolean;
	    notes?: string;
	
	    static createFrom(source: any = {}) {
	        return new InstallCustomDepChoice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.stagedPath = source["stagedPath"];
	        this.restoreTarget = source["restoreTarget"];
	        this.available = source["available"];
	        this.selected = source["selected"];
	        this.targetExists = source["targetExists"];
	        this.notes = source["notes"];
	    }
	}
	export class InstallStagedFile {
	    relPath: string;
	    action: string;
	    note?: string;
	    sizeBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new InstallStagedFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relPath = source["relPath"];
	        this.action = source["action"];
	        this.note = source["note"];
	        this.sizeBytes = source["sizeBytes"];
	    }
	}
	export class InstallPlan {
	    planId: string;
	    sourceSkillKey: string;
	    skillName: string;
	    fromAgentType: string;
	    toSourceId: string;
	    toAgentType: string;
	    mode: string;
	    targetDir: string;
	    targetExists: boolean;
	    stagedDir: string;
	    needsAdaptation: boolean;
	    adaptationSummary: string;
	    skillMdPreview?: string;
	    stagedFiles: InstallStagedFile[];
	    customDeps: InstallCustomDepChoice[];
	    cliDeps: CLIDependency[];
	    warnings?: string[];
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new InstallPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.planId = source["planId"];
	        this.sourceSkillKey = source["sourceSkillKey"];
	        this.skillName = source["skillName"];
	        this.fromAgentType = source["fromAgentType"];
	        this.toSourceId = source["toSourceId"];
	        this.toAgentType = source["toAgentType"];
	        this.mode = source["mode"];
	        this.targetDir = source["targetDir"];
	        this.targetExists = source["targetExists"];
	        this.stagedDir = source["stagedDir"];
	        this.needsAdaptation = source["needsAdaptation"];
	        this.adaptationSummary = source["adaptationSummary"];
	        this.skillMdPreview = source["skillMdPreview"];
	        this.stagedFiles = this.convertValues(source["stagedFiles"], InstallStagedFile);
	        this.customDeps = this.convertValues(source["customDeps"], InstallCustomDepChoice);
	        this.cliDeps = this.convertValues(source["cliDeps"], CLIDependency);
	        this.warnings = source["warnings"];
	        this.createdAt = source["createdAt"];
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
	export class InstallPlanRequest {
	    sourceSkillKey: string;
	    targetSourceId: string;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new InstallPlanRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sourceSkillKey = source["sourceSkillKey"];
	        this.targetSourceId = source["targetSourceId"];
	        this.mode = source["mode"];
	    }
	}
	
	export class PreviewData {
	    skillKey: string;
	    skillName: string;
	    sourceLabel: string;
	    agentType: string;
	    description?: string;
	    summary?: string;
	    fileKey: string;
	    fileName: string;
	    previewKind: string;
	    text?: string;
	    localPath?: string;
	    driveUrl?: string;
	    sizeBytes: number;
	    cliDeps: CLIDependency[];
	    customDeps: CustomDependency[];
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new PreviewData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skillKey = source["skillKey"];
	        this.skillName = source["skillName"];
	        this.sourceLabel = source["sourceLabel"];
	        this.agentType = source["agentType"];
	        this.description = source["description"];
	        this.summary = source["summary"];
	        this.fileKey = source["fileKey"];
	        this.fileName = source["fileName"];
	        this.previewKind = source["previewKind"];
	        this.text = source["text"];
	        this.localPath = source["localPath"];
	        this.driveUrl = source["driveUrl"];
	        this.sizeBytes = source["sizeBytes"];
	        this.cliDeps = this.convertValues(source["cliDeps"], CLIDependency);
	        this.customDeps = this.convertValues(source["customDeps"], CustomDependency);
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
	export class CustomWorkflowOption {
	    id: string;
	    label: string;
	    hint?: string;
	    recommended?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CustomWorkflowOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.hint = source["hint"];
	        this.recommended = source["recommended"];
	    }
	}
	export class CustomWorkflowPhase {
	    id: string;
	    title: string;
	
	    static createFrom(source: any = {}) {
	        return new CustomWorkflowPhase(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	    }
	}
	export class CustomWorkflowSpec {
	    id: string;
	    slug: string;
	    name: string;
	    description: string;
	    badge?: string;
	    layoutId: string;
	    starterPrompt?: string;
	    starterPlaceholder?: string;
	    starterOptions?: CustomWorkflowOption[];
	    phases?: CustomWorkflowPhase[];
	    createdAt?: string;
	    updatedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new CustomWorkflowSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.slug = source["slug"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.badge = source["badge"];
	        this.layoutId = source["layoutId"];
	        this.starterPrompt = source["starterPrompt"];
	        this.starterPlaceholder = source["starterPlaceholder"];
	        this.starterOptions = this.convertValues(source["starterOptions"], CustomWorkflowOption);
	        this.phases = this.convertValues(source["phases"], CustomWorkflowPhase);
	        this.createdAt = source["createdAt"];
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
	export class SkillSourceConfig {
	    id: string;
	    label: string;
	    agentType: string;
	    localDir: string;
	    enabled: boolean;
	    builtIn: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SkillSourceConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.agentType = source["agentType"];
	        this.localDir = source["localDir"];
	        this.enabled = source["enabled"];
	        this.builtIn = source["builtIn"];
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
	    notesLocalDir: string;
	    notesDriveFolderId: string;
	    notesDriveFolderName: string;
	    clipsLocalDir: string;
	    clipsDriveFolderId: string;
	    clipsDriveFolderName: string;
	    whisperBinaryPath: string;
	    driftBinaryPath: string;
	    whisperModelName: string;
	    whisperCaptionMode: string;
	    ytDlpCookiesBrowser: string;
	    ytDlpCookiesFile: string;
	    skillsDriveFolderId: string;
	    skillsDriveFolderName: string;
	    skillsIncludeEnv: boolean;
	    skillsAutoManifest: boolean;
	    skillsSources: SkillSourceConfig[];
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
	        this.notesLocalDir = source["notesLocalDir"];
	        this.notesDriveFolderId = source["notesDriveFolderId"];
	        this.notesDriveFolderName = source["notesDriveFolderName"];
	        this.clipsLocalDir = source["clipsLocalDir"];
	        this.clipsDriveFolderId = source["clipsDriveFolderId"];
	        this.clipsDriveFolderName = source["clipsDriveFolderName"];
	        this.whisperBinaryPath = source["whisperBinaryPath"];
	        this.driftBinaryPath = source["driftBinaryPath"];
	        this.whisperModelName = source["whisperModelName"];
	        this.whisperCaptionMode = source["whisperCaptionMode"];
	        this.ytDlpCookiesBrowser = source["ytDlpCookiesBrowser"];
	        this.ytDlpCookiesFile = source["ytDlpCookiesFile"];
	        this.skillsDriveFolderId = source["skillsDriveFolderId"];
	        this.skillsDriveFolderName = source["skillsDriveFolderName"];
	        this.skillsIncludeEnv = source["skillsIncludeEnv"];
	        this.skillsAutoManifest = source["skillsAutoManifest"];
	        this.skillsSources = this.convertValues(source["skillsSources"], SkillSourceConfig);
	        this.autoCheckUpdates = source["autoCheckUpdates"];
	        this.sidebarCollapsed = source["sidebarCollapsed"];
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
	
	export class SkillStatus {
	    coreSkillPath: string;
	    auditSkillPath: string;
	    maintainerSkillPath: string;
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
	        this.maintainerSkillPath = source["maintainerSkillPath"];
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

export namespace studio {
	
	export class AILayoutSpec {
	    id: string;
	    name: string;
	    description: string;
	    bestFor: string[];
	    protocolSkillKey?: string;
	    available: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AILayoutSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.bestFor = source["bestFor"];
	        this.protocolSkillKey = source["protocolSkillKey"];
	        this.available = source["available"];
	    }
	}
	export class AnswerSubmission {
	    questionId: string;
	    prompt?: string;
	    optionIds?: string[];
	    optionTexts?: string[];
	    writeIn?: string;
	
	    static createFrom(source: any = {}) {
	        return new AnswerSubmission(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.questionId = source["questionId"];
	        this.prompt = source["prompt"];
	        this.optionIds = source["optionIds"];
	        this.optionTexts = source["optionTexts"];
	        this.writeIn = source["writeIn"];
	    }
	}
	export class BlueprintSlotSpec {
	    key: string;
	    label: string;
	    placeholder: string;
	    acceptsAsset: boolean;
	    defaultRole?: string;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintSlotSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = source["label"];
	        this.placeholder = source["placeholder"];
	        this.acceptsAsset = source["acceptsAsset"];
	        this.defaultRole = source["defaultRole"];
	    }
	}
	export class BlueprintArchetype {
	    id: string;
	    name: string;
	    description: string;
	    aspect: string;
	    slots: BlueprintSlotSpec[];
	
	    static createFrom(source: any = {}) {
	        return new BlueprintArchetype(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.aspect = source["aspect"];
	        this.slots = this.convertValues(source["slots"], BlueprintSlotSpec);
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
	export class BlueprintItemResult {
	    itemId: string;
	    status: string;
	    resultPath?: string;
	    resultPreviewUrl?: string;
	    summary?: string;
	    origin?: string;
	    sourcePath?: string;
	    sourceName?: string;
	    role?: string;
	    mode?: string;
	    purpose?: string;
	    parentItemId?: string;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintItemResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.status = source["status"];
	        this.resultPath = source["resultPath"];
	        this.resultPreviewUrl = source["resultPreviewUrl"];
	        this.summary = source["summary"];
	        this.origin = source["origin"];
	        this.sourcePath = source["sourcePath"];
	        this.sourceName = source["sourceName"];
	        this.role = source["role"];
	        this.mode = source["mode"];
	        this.purpose = source["purpose"];
	        this.parentItemId = source["parentItemId"];
	    }
	}
	export class BlueprintItem {
	    id: string;
	    sourcePath: string;
	    sourceName: string;
	    sourcePreviewUrl?: string;
	    role: string;
	    mode: string;
	    tweaks?: string[];
	    customText?: string;
	    placement?: string;
	    note?: string;
	    purpose?: string;
	    origin?: string;
	    createdByTurn?: number;
	    parentItemId?: string;
	    locked?: boolean;
	    result?: BlueprintItemResult;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.sourcePath = source["sourcePath"];
	        this.sourceName = source["sourceName"];
	        this.sourcePreviewUrl = source["sourcePreviewUrl"];
	        this.role = source["role"];
	        this.mode = source["mode"];
	        this.tweaks = source["tweaks"];
	        this.customText = source["customText"];
	        this.placement = source["placement"];
	        this.note = source["note"];
	        this.purpose = source["purpose"];
	        this.origin = source["origin"];
	        this.createdByTurn = source["createdByTurn"];
	        this.parentItemId = source["parentItemId"];
	        this.locked = source["locked"];
	        this.result = this.convertValues(source["result"], BlueprintItemResult);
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
	export class BlueprintInput {
	    compositionStyle?: string;
	    items?: BlueprintItem[];
	
	    static createFrom(source: any = {}) {
	        return new BlueprintInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.compositionStyle = source["compositionStyle"];
	        this.items = this.convertValues(source["items"], BlueprintItem);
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
	
	
	export class BlueprintLayer {
	    order: number;
	    phaseId?: string;
	    name: string;
	    role: string;
	    text?: string;
	    sourcePath?: string;
	    previewUrl?: string;
	    fontSpec?: string;
	    treatment?: string;
	    locked?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintLayer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.order = source["order"];
	        this.phaseId = source["phaseId"];
	        this.name = source["name"];
	        this.role = source["role"];
	        this.text = source["text"];
	        this.sourcePath = source["sourcePath"];
	        this.previewUrl = source["previewUrl"];
	        this.fontSpec = source["fontSpec"];
	        this.treatment = source["treatment"];
	        this.locked = source["locked"];
	    }
	}
	
	export class UIAction {
	    id: string;
	    phaseId?: string;
	    label: string;
	    kind: string;
	    target?: string;
	    description?: string;
	
	    static createFrom(source: any = {}) {
	        return new UIAction(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.phaseId = source["phaseId"];
	        this.label = source["label"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.description = source["description"];
	    }
	}
	export class OutputItem {
	    id: string;
	    phaseId?: string;
	    kind: string;
	    title: string;
	    subtitle?: string;
	    content?: string;
	    localPath?: string;
	    previewUrl?: string;
	    badge?: string;
	    locked?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new OutputItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.phaseId = source["phaseId"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.subtitle = source["subtitle"];
	        this.content = source["content"];
	        this.localPath = source["localPath"];
	        this.previewUrl = source["previewUrl"];
	        this.badge = source["badge"];
	        this.locked = source["locked"];
	    }
	}
	export class SelectedAssetItem {
	    id: string;
	    phaseId?: string;
	    name: string;
	    key?: string;
	    localPath: string;
	    driveFileId?: string;
	    role: string;
	    purpose: string;
	    previewUrl?: string;
	    source?: string;
	    locked?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SelectedAssetItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.phaseId = source["phaseId"];
	        this.name = source["name"];
	        this.key = source["key"];
	        this.localPath = source["localPath"];
	        this.driveFileId = source["driveFileId"];
	        this.role = source["role"];
	        this.purpose = source["purpose"];
	        this.previewUrl = source["previewUrl"];
	        this.source = source["source"];
	        this.locked = source["locked"];
	    }
	}
	export class RightPaneState {
	    title: string;
	    subtitle?: string;
	    linkedPhaseIds?: string[];
	    joinedTabTitle?: string;
	    selectedAssets?: SelectedAssetItem[];
	    blueprintLayers?: BlueprintLayer[];
	    outputs?: OutputItem[];
	    actions?: UIAction[];
	
	    static createFrom(source: any = {}) {
	        return new RightPaneState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.subtitle = source["subtitle"];
	        this.linkedPhaseIds = source["linkedPhaseIds"];
	        this.joinedTabTitle = source["joinedTabTitle"];
	        this.selectedAssets = this.convertValues(source["selectedAssets"], SelectedAssetItem);
	        this.blueprintLayers = this.convertValues(source["blueprintLayers"], BlueprintLayer);
	        this.outputs = this.convertValues(source["outputs"], OutputItem);
	        this.actions = this.convertValues(source["actions"], UIAction);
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
	export class QuestionOption {
	    id: string;
	    label: string;
	    hint?: string;
	    recommended?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new QuestionOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.hint = source["hint"];
	        this.recommended = source["recommended"];
	    }
	}
	export class QuestionItem {
	    id: string;
	    prompt: string;
	    detail?: string;
	    kind: string;
	    multiSelect?: boolean;
	    allowWriteIn: boolean;
	    placeholder?: string;
	    options?: QuestionOption[];
	
	    static createFrom(source: any = {}) {
	        return new QuestionItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.prompt = source["prompt"];
	        this.detail = source["detail"];
	        this.kind = source["kind"];
	        this.multiSelect = source["multiSelect"];
	        this.allowWriteIn = source["allowWriteIn"];
	        this.placeholder = source["placeholder"];
	        this.options = this.convertValues(source["options"], QuestionOption);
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
	export class SubPhaseNode {
	    id: string;
	    title: string;
	    status: string;
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new SubPhaseNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.status = source["status"];
	        this.note = source["note"];
	    }
	}
	export class PhaseNode {
	    id: string;
	    title: string;
	    status: string;
	    summary?: string;
	    subPhases?: SubPhaseNode[];
	
	    static createFrom(source: any = {}) {
	        return new PhaseNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.status = source["status"];
	        this.summary = source["summary"];
	        this.subPhases = this.convertValues(source["subPhases"], SubPhaseNode);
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
	export class PulseEvent {
	    kind: string;
	    detail: string;
	    toolName?: string;
	    timestamp: string;
	
	    static createFrom(source: any = {}) {
	        return new PulseEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.detail = source["detail"];
	        this.toolName = source["toolName"];
	        this.timestamp = source["timestamp"];
	    }
	}
	export class PulseState {
	    understanding: string;
	    doing: string;
	    next: string;
	    currentTool?: string;
	    updatedAt?: string;
	    recentEvents?: PulseEvent[];
	
	    static createFrom(source: any = {}) {
	        return new PulseState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.understanding = source["understanding"];
	        this.doing = source["doing"];
	        this.next = source["next"];
	        this.currentTool = source["currentTool"];
	        this.updatedAt = source["updatedAt"];
	        this.recentEvents = this.convertValues(source["recentEvents"], PulseEvent);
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
	export class TurnAttachment {
	    key?: string;
	    name: string;
	    localPath: string;
	    relDir?: string;
	    source: string;
	    role?: string;
	    category?: string;
	    previewKind?: string;
	    previewUrl?: string;
	
	    static createFrom(source: any = {}) {
	        return new TurnAttachment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.localPath = source["localPath"];
	        this.relDir = source["relDir"];
	        this.source = source["source"];
	        this.role = source["role"];
	        this.category = source["category"];
	        this.previewKind = source["previewKind"];
	        this.previewUrl = source["previewUrl"];
	    }
	}
	export class Checkpoint {
	    id: string;
	    branchId: string;
	    index: number;
	    createdAt: string;
	    phaseId?: string;
	    subPhaseId?: string;
	    turnSummary: string;
	    userWriteIn?: string;
	    submittedAnswers?: AnswerSubmission[];
	    attachments?: TurnAttachment[];
	    pulseSnapshot: PulseState;
	    phasesSnapshot?: PhaseNode[];
	    questionsSnapshot?: QuestionItem[];
	    rightPaneSnapshot: RightPaneState;
	    contextSnapshot?: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new Checkpoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.branchId = source["branchId"];
	        this.index = source["index"];
	        this.createdAt = source["createdAt"];
	        this.phaseId = source["phaseId"];
	        this.subPhaseId = source["subPhaseId"];
	        this.turnSummary = source["turnSummary"];
	        this.userWriteIn = source["userWriteIn"];
	        this.submittedAnswers = this.convertValues(source["submittedAnswers"], AnswerSubmission);
	        this.attachments = this.convertValues(source["attachments"], TurnAttachment);
	        this.pulseSnapshot = this.convertValues(source["pulseSnapshot"], PulseState);
	        this.phasesSnapshot = this.convertValues(source["phasesSnapshot"], PhaseNode);
	        this.questionsSnapshot = this.convertValues(source["questionsSnapshot"], QuestionItem);
	        this.rightPaneSnapshot = this.convertValues(source["rightPaneSnapshot"], RightPaneState);
	        this.contextSnapshot = source["contextSnapshot"];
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
	export class CreativeBrief {
	    energy?: string;
	    thumbText?: string;
	
	    static createFrom(source: any = {}) {
	        return new CreativeBrief(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.energy = source["energy"];
	        this.thumbText = source["thumbText"];
	    }
	}
	export class LocalFileEntry {
	    name: string;
	    path: string;
	    isDir: boolean;
	    sizeBytes: number;
	    modifiedAt: string;
	    previewKind: string;
	    previewUrl?: string;
	
	    static createFrom(source: any = {}) {
	        return new LocalFileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.isDir = source["isDir"];
	        this.sizeBytes = source["sizeBytes"];
	        this.modifiedAt = source["modifiedAt"];
	        this.previewKind = source["previewKind"];
	        this.previewUrl = source["previewUrl"];
	    }
	}
	export class LocalBrowseResult {
	    dir: string;
	    parentDir?: string;
	    entries: LocalFileEntry[];
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new LocalBrowseResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.parentDir = source["parentDir"];
	        this.entries = this.convertValues(source["entries"], LocalFileEntry);
	        this.error = source["error"];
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
	
	
	export class PermissionRequest {
	    rule: string;
	    toolName?: string;
	    serverName?: string;
	    mcpToolName?: string;
	    reason: string;
	    status: string;
	    requestedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new PermissionRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rule = source["rule"];
	        this.toolName = source["toolName"];
	        this.serverName = source["serverName"];
	        this.mcpToolName = source["mcpToolName"];
	        this.reason = source["reason"];
	        this.status = source["status"];
	        this.requestedAt = source["requestedAt"];
	    }
	}
	
	export class PhotopeaStatus {
	    running: boolean;
	    canvasReady: boolean;
	    port?: number;
	    url?: string;
	    wsUrl?: string;
	    shimConfigured: boolean;
	    shimPath?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new PhotopeaStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.canvasReady = source["canvasReady"];
	        this.port = source["port"];
	        this.url = source["url"];
	        this.wsUrl = source["wsUrl"];
	        this.shimConfigured = source["shimConfigured"];
	        this.shimPath = source["shimPath"];
	        this.error = source["error"];
	    }
	}
	
	
	
	
	
	
	export class SubmitTurnRequest {
	    sessionId: string;
	    writeIn: string;
	    answers?: AnswerSubmission[];
	    attachments?: TurnAttachment[];
	    blueprint?: BlueprintInput;
	    brief?: CreativeBrief;
	
	    static createFrom(source: any = {}) {
	        return new SubmitTurnRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.writeIn = source["writeIn"];
	        this.answers = this.convertValues(source["answers"], AnswerSubmission);
	        this.attachments = this.convertValues(source["attachments"], TurnAttachment);
	        this.blueprint = this.convertValues(source["blueprint"], BlueprintInput);
	        this.brief = this.convertValues(source["brief"], CreativeBrief);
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
	export class Session {
	    id: string;
	    title: string;
	    workflowId: string;
	    createdAt: string;
	    updatedAt: string;
	    status: string;
	    activeBranchId: string;
	    phases?: PhaseNode[];
	    activePhaseId?: string;
	    activeSubPhaseId?: string;
	    turnSummary?: string;
	    pulse: PulseState;
	    pendingQuestions?: QuestionItem[];
	    rightPane: RightPaneState;
	    blueprint?: BlueprintInput;
	    brief?: CreativeBrief;
	    context?: Record<string, any>;
	    userRemovals?: string[];
	    excludedAssets?: string[];
	    checkpoints?: Checkpoint[];
	    allowedPermissions?: string[];
	    pendingPermissions?: PermissionRequest[];
	    lastTurnInput?: SubmitTurnRequest;
	    lastError?: string;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.workflowId = source["workflowId"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.status = source["status"];
	        this.activeBranchId = source["activeBranchId"];
	        this.phases = this.convertValues(source["phases"], PhaseNode);
	        this.activePhaseId = source["activePhaseId"];
	        this.activeSubPhaseId = source["activeSubPhaseId"];
	        this.turnSummary = source["turnSummary"];
	        this.pulse = this.convertValues(source["pulse"], PulseState);
	        this.pendingQuestions = this.convertValues(source["pendingQuestions"], QuestionItem);
	        this.rightPane = this.convertValues(source["rightPane"], RightPaneState);
	        this.blueprint = this.convertValues(source["blueprint"], BlueprintInput);
	        this.brief = this.convertValues(source["brief"], CreativeBrief);
	        this.context = source["context"];
	        this.userRemovals = source["userRemovals"];
	        this.excludedAssets = source["excludedAssets"];
	        this.checkpoints = this.convertValues(source["checkpoints"], Checkpoint);
	        this.allowedPermissions = source["allowedPermissions"];
	        this.pendingPermissions = this.convertValues(source["pendingPermissions"], PermissionRequest);
	        this.lastTurnInput = this.convertValues(source["lastTurnInput"], SubmitTurnRequest);
	        this.lastError = source["lastError"];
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
	
	
	
	
	export class WorkflowPreset {
	    id: string;
	    name: string;
	    description: string;
	    defaultSkill?: string;
	    badge?: string;
	
	    static createFrom(source: any = {}) {
	        return new WorkflowPreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.defaultSkill = source["defaultSkill"];
	        this.badge = source["badge"];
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

