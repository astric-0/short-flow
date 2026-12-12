export namespace main {
	
	export class BootstrapState {
	    version: string;
	    baseDir: string;
	    settings: store.Settings;
	    agents: store.AgentStatus[];
	    agentsFilePath: string;
	    oauth: store.OAuthStatus;
	    skill: store.SkillStatus;
	    tasks: tasks.Task[];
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
	        this.tasks = this.convertValues(source["tasks"], tasks.Task);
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
	        this.env = source["env"];
	        this.modelsCommand = source["modelsCommand"];
	        this.modelsArgs = source["modelsArgs"];
	        this.available = source["available"];
	        this.resolvedCommand = source["resolvedCommand"];
	    }
	}
	export class OAuthStatus {
	    hasClientSecret: boolean;
	    hasToken: boolean;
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
	    agentModels: Record<string, string>;
	    autoCheckUpdates: boolean;
	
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
	        this.agentModels = source["agentModels"];
	        this.autoCheckUpdates = source["autoCheckUpdates"];
	    }
	}
	export class SkillStatus {
	    coreSkillPath: string;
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
	        this.agentSkillPath = source["agentSkillPath"];
	        this.agentSkillInstalled = source["agentSkillInstalled"];
	        this.channelProfilePath = source["channelProfilePath"];
	        this.learningsPath = source["learningsPath"];
	        this.learningsCount = source["learningsCount"];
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

