export namespace assistant {
	
	export class Source {
	    n: number;
	    id: string;
	    title: string;
	    number: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new Source(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.n = source["n"];
	        this.id = source["id"];
	        this.title = source["title"];
	        this.number = source["number"];
	        this.kind = source["kind"];
	    }
	}
	export class Turn {
	    role: string;
	    content: string;
	    sent?: string;
	    sources?: Source[];
	    stats?: llm.GenStats;
	    // Go type: time
	    at: any;
	
	    static createFrom(source: any = {}) {
	        return new Turn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.role = source["role"];
	        this.content = source["content"];
	        this.sent = source["sent"];
	        this.sources = this.convertValues(source["sources"], Source);
	        this.stats = this.convertValues(source["stats"], llm.GenStats);
	        this.at = this.convertValues(source["at"], null);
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
	export class Conversation {
	    id: string;
	    policyId?: string;
	    title: string;
	    state: string;
	    turns: Turn[];
	    // Go type: time
	    created: any;
	    // Go type: time
	    updated: any;
	
	    static createFrom(source: any = {}) {
	        return new Conversation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.policyId = source["policyId"];
	        this.title = source["title"];
	        this.state = source["state"];
	        this.turns = this.convertValues(source["turns"], Turn);
	        this.created = this.convertValues(source["created"], null);
	        this.updated = this.convertValues(source["updated"], null);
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
	export class LetterRequest {
	    policyId: string;
	    stance: string;
	    points: string;
	    recipientName: string;
	    recipientOffice: string;
	    senderName: string;
	    senderAddress: string;
	
	    static createFrom(source: any = {}) {
	        return new LetterRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.policyId = source["policyId"];
	        this.stance = source["stance"];
	        this.points = source["points"];
	        this.recipientName = source["recipientName"];
	        this.recipientOffice = source["recipientOffice"];
	        this.senderName = source["senderName"];
	        this.senderAddress = source["senderAddress"];
	    }
	}
	

}

export namespace config {
	
	export class Feed {
	    id: string;
	    label: string;
	    url: string;
	    state: string;
	    kind: string;
	    enabled: boolean;
	    local: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Feed(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.url = source["url"];
	        this.state = source["state"];
	        this.kind = source["kind"];
	        this.enabled = source["enabled"];
	        this.local = source["local"];
	    }
	}
	export class FollowedLegislator {
	    id: string;
	    name: string;
	    state: string;
	    chamber: string;
	    district: string;
	    party: string;
	    maCode?: string;
	    sponsored: boolean;
	    cosponsored: boolean;
	    votes: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FollowedLegislator(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.state = source["state"];
	        this.chamber = source["chamber"];
	        this.district = source["district"];
	        this.party = source["party"];
	        this.maCode = source["maCode"];
	        this.sponsored = source["sponsored"];
	        this.cosponsored = source["cosponsored"];
	        this.votes = source["votes"];
	    }
	}
	export class Follow {
	    legislators: FollowedLegislator[];
	    topics: string[];
	    legistar: string;
	    locality: string;
	
	    static createFrom(source: any = {}) {
	        return new Follow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.legislators = this.convertValues(source["legislators"], FollowedLegislator);
	        this.topics = source["topics"];
	        this.legistar = source["legistar"];
	        this.locality = source["locality"];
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
	
	export class SMTP {
	    host: string;
	    port: number;
	    username: string;
	    password: string;
	    from: string;
	    tls: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SMTP(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.password = source["password"];
	        this.from = source["from"];
	        this.tls = source["tls"];
	    }
	}
	export class Settings {
	    state: string;
	    name: string;
	    email: string;
	    address: string;
	    district: string;
	    openStatesKey: string;
	    place?: string;
	    modelPath: string;
	    threads: number;
	    decodeThreads: number;
	    contextSize: number;
	    temperature: number;
	    autoSummarize: boolean;
	    sources: Record<string, boolean>;
	    feeds: Feed[];
	    smtp: SMTP;
	    follow: Follow;
	    onboardingDone: boolean;
	    modelDownloadPaused?: boolean;
	    updateCheck: boolean;
	    updateBetas: boolean;
	    updateSkipped?: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.name = source["name"];
	        this.email = source["email"];
	        this.address = source["address"];
	        this.district = source["district"];
	        this.openStatesKey = source["openStatesKey"];
	        this.place = source["place"];
	        this.modelPath = source["modelPath"];
	        this.threads = source["threads"];
	        this.decodeThreads = source["decodeThreads"];
	        this.contextSize = source["contextSize"];
	        this.temperature = source["temperature"];
	        this.autoSummarize = source["autoSummarize"];
	        this.sources = source["sources"];
	        this.feeds = this.convertValues(source["feeds"], Feed);
	        this.smtp = this.convertValues(source["smtp"], SMTP);
	        this.follow = this.convertValues(source["follow"], Follow);
	        this.onboardingDone = source["onboardingDone"];
	        this.modelDownloadPaused = source["modelDownloadPaused"];
	        this.updateCheck = source["updateCheck"];
	        this.updateBetas = source["updateBetas"];
	        this.updateSkipped = source["updateSkipped"];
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

export namespace llm {
	
	export class GenStats {
	    promptTokens: number;
	    cachedTokens: number;
	    generatedTokens: number;
	    prefillTime: number;
	    genTime: number;
	    prefillTps: number;
	    genTps: number;
	    stopReason: string;
	
	    static createFrom(source: any = {}) {
	        return new GenStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.promptTokens = source["promptTokens"];
	        this.cachedTokens = source["cachedTokens"];
	        this.generatedTokens = source["generatedTokens"];
	        this.prefillTime = source["prefillTime"];
	        this.genTime = source["genTime"];
	        this.prefillTps = source["prefillTps"];
	        this.genTps = source["genTps"];
	        this.stopReason = source["stopReason"];
	    }
	}

}

export namespace mail {
	
	export class Message {
	    to: string[];
	    cc: string[];
	    subject: string;
	    body: string;
	
	    static createFrom(source: any = {}) {
	        return new Message(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.to = source["to"];
	        this.cc = source["cc"];
	        this.subject = source["subject"];
	        this.body = source["body"];
	    }
	}

}

export namespace main {
	
	export class UpdateState {
	    current: string;
	    enabled: boolean;
	    checking: boolean;
	    checkedAt?: string;
	    available?: update.Release;
	    skipped?: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.enabled = source["enabled"];
	        this.checking = source["checking"];
	        this.checkedAt = source["checkedAt"];
	        this.available = this.convertValues(source["available"], update.Release);
	        this.skipped = source["skipped"];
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
	export class Stats {
	    total: number;
	    federal: number;
	    state: number;
	    starred: number;
	    refreshing: boolean;
	    lastRefresh: string;
	
	    static createFrom(source: any = {}) {
	        return new Stats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.federal = source["federal"];
	        this.state = source["state"];
	        this.starred = source["starred"];
	        this.refreshing = source["refreshing"];
	        this.lastRefresh = source["lastRefresh"];
	    }
	}
	export class ModelStatus {
	    state: string;
	    name: string;
	    path: string;
	    sizeBytes: number;
	    memoryBytes: number;
	    threads: number;
	    decodeThreads: number;
	    loadMs: number;
	    loadProgress: number;
	    describe: string;
	    error?: string;
	    download?: modelmgr.Progress;
	    lastPrefillTps: number;
	    lastGenTps: number;
	    busy: string;
	    busyKey: string;
	
	    static createFrom(source: any = {}) {
	        return new ModelStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.sizeBytes = source["sizeBytes"];
	        this.memoryBytes = source["memoryBytes"];
	        this.threads = source["threads"];
	        this.decodeThreads = source["decodeThreads"];
	        this.loadMs = source["loadMs"];
	        this.loadProgress = source["loadProgress"];
	        this.describe = source["describe"];
	        this.error = source["error"];
	        this.download = this.convertValues(source["download"], modelmgr.Progress);
	        this.lastPrefillTps = source["lastPrefillTps"];
	        this.lastGenTps = source["lastGenTps"];
	        this.busy = source["busy"];
	        this.busyKey = source["busyKey"];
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
	export class Bootstrap {
	    version: string;
	    platform: string;
	    dataDir: string;
	    settings: config.Settings;
	    states: policy.State[];
	    sources: sources.Info[];
	    lastRun: Record<string, sources.Progress>;
	    model: ModelStatus;
	    stats: Stats;
	    reps?: reps.Result;
	    smtpReady: boolean;
	    update: UpdateState;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Bootstrap(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.platform = source["platform"];
	        this.dataDir = source["dataDir"];
	        this.settings = this.convertValues(source["settings"], config.Settings);
	        this.states = this.convertValues(source["states"], policy.State);
	        this.sources = this.convertValues(source["sources"], sources.Info);
	        this.lastRun = this.convertValues(source["lastRun"], sources.Progress, true);
	        this.model = this.convertValues(source["model"], ModelStatus);
	        this.stats = this.convertValues(source["stats"], Stats);
	        this.reps = this.convertValues(source["reps"], reps.Result);
	        this.smtpReady = source["smtpReady"];
	        this.update = this.convertValues(source["update"], UpdateState);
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
	export class FollowItem {
	    policy?: policy.Policy;
	    reasons: string[];
	    kinds: string[];
	
	    static createFrom(source: any = {}) {
	        return new FollowItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.policy = this.convertValues(source["policy"], policy.Policy);
	        this.reasons = source["reasons"];
	        this.kinds = source["kinds"];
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
	export class KeyCheck {
	    status: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new KeyCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.message = source["message"];
	    }
	}
	export class PersonVote {
	    date: string;
	    org: string;
	    motion: string;
	    option: string;
	    result: string;
	
	    static createFrom(source: any = {}) {
	        return new PersonVote(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.org = source["org"];
	        this.motion = source["motion"];
	        this.option = source["option"];
	        this.result = source["result"];
	    }
	}
	export class LegislatorBill {
	    policy?: policy.Policy;
	    role?: string;
	    votes: PersonVote[];
	
	    static createFrom(source: any = {}) {
	        return new LegislatorBill(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.policy = this.convertValues(source["policy"], policy.Policy);
	        this.role = source["role"];
	        this.votes = this.convertValues(source["votes"], PersonVote);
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
	export class LetterDraft {
	    subject: string;
	    body: string;
	
	    static createFrom(source: any = {}) {
	        return new LetterDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.subject = source["subject"];
	        this.body = source["body"];
	    }
	}
	
	
	export class PolicyDetail {
	    policy?: policy.Policy;
	    stateName: string;
	    hasText: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PolicyDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.policy = this.convertValues(source["policy"], policy.Policy);
	        this.stateName = source["stateName"];
	        this.hasText = source["hasText"];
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

export namespace modelmgr {
	
	export class Progress {
	    done: number;
	    total: number;
	    rate: number;
	    phase: string;
	
	    static createFrom(source: any = {}) {
	        return new Progress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.done = source["done"];
	        this.total = source["total"];
	        this.rate = source["rate"];
	        this.phase = source["phase"];
	    }
	}

}

export namespace policy {
	
	export class Action {
	    date: string;
	    org?: string;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.org = source["org"];
	        this.text = source["text"];
	    }
	}
	export class Filter {
	    state: string;
	    level: string;
	    kinds: string[];
	    query: string;
	    starred: boolean;
	    limit: number;
	
	    static createFrom(source: any = {}) {
	        return new Filter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.level = source["level"];
	        this.kinds = source["kinds"];
	        this.query = source["query"];
	        this.starred = source["starred"];
	        this.limit = source["limit"];
	    }
	}
	export class Voter {
	    name: string;
	    personId?: string;
	    option: string;
	
	    static createFrom(source: any = {}) {
	        return new Voter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.personId = source["personId"];
	        this.option = source["option"];
	    }
	}
	export class Vote {
	    date: string;
	    org?: string;
	    motion: string;
	    result?: string;
	    yes: number;
	    no: number;
	    other: number;
	    voters?: Voter[];
	
	    static createFrom(source: any = {}) {
	        return new Vote(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.org = source["org"];
	        this.motion = source["motion"];
	        this.result = source["result"];
	        this.yes = source["yes"];
	        this.no = source["no"];
	        this.other = source["other"];
	        this.voters = this.convertValues(source["voters"], Voter);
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
	export class Sponsor {
	    name: string;
	    personId?: string;
	    primary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Sponsor(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.personId = source["personId"];
	        this.primary = source["primary"];
	    }
	}
	export class Summary {
	    text: string;
	    model: string;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.model = source["model"];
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
	export class Policy {
	    id: string;
	    source: string;
	    sourceName: string;
	    level: string;
	    state: string;
	    states?: string[];
	    kind: string;
	    number: string;
	    title: string;
	    abstract: string;
	    agency: string;
	    status: string;
	    // Go type: time
	    published: any;
	    // Go type: time
	    updated: any;
	    effectiveOn?: string;
	    commentsClose?: string;
	    url: string;
	    textUrl?: string;
	    topics?: string[];
	    summary?: Summary;
	    starred: boolean;
	    // Go type: time
	    fetchedAt: any;
	    locality?: string;
	    docket?: string;
	    hearingAt?: string;
	    match?: string;
	    sponsors?: Sponsor[];
	    actions?: Action[];
	    votes?: Vote[];
	
	    static createFrom(source: any = {}) {
	        return new Policy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.source = source["source"];
	        this.sourceName = source["sourceName"];
	        this.level = source["level"];
	        this.state = source["state"];
	        this.states = source["states"];
	        this.kind = source["kind"];
	        this.number = source["number"];
	        this.title = source["title"];
	        this.abstract = source["abstract"];
	        this.agency = source["agency"];
	        this.status = source["status"];
	        this.published = this.convertValues(source["published"], null);
	        this.updated = this.convertValues(source["updated"], null);
	        this.effectiveOn = source["effectiveOn"];
	        this.commentsClose = source["commentsClose"];
	        this.url = source["url"];
	        this.textUrl = source["textUrl"];
	        this.topics = source["topics"];
	        this.summary = this.convertValues(source["summary"], Summary);
	        this.starred = source["starred"];
	        this.fetchedAt = this.convertValues(source["fetchedAt"], null);
	        this.locality = source["locality"];
	        this.docket = source["docket"];
	        this.hearingAt = source["hearingAt"];
	        this.match = source["match"];
	        this.sponsors = this.convertValues(source["sponsors"], Sponsor);
	        this.actions = this.convertValues(source["actions"], Action);
	        this.votes = this.convertValues(source["votes"], Vote);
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
	
	export class State {
	    code: string;
	    name: string;
	    legislature: string;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.name = source["name"];
	        this.legislature = source["legislature"];
	    }
	}
	
	export class Topic {
	    name: string;
	    words: string[];
	
	    static createFrom(source: any = {}) {
	        return new Topic(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.words = source["words"];
	    }
	}
	

}

export namespace reps {
	
	export class CommitteeSeat {
	    committee: string;
	    chamber: string;
	    role: string;
	    url?: string;
	
	    static createFrom(source: any = {}) {
	        return new CommitteeSeat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.committee = source["committee"];
	        this.chamber = source["chamber"];
	        this.role = source["role"];
	        this.url = source["url"];
	    }
	}
	export class Districts {
	    matched: string;
	    state: string;
	    congressional: string;
	    congress: number;
	    upper: string;
	    upperName: string;
	    upperLines: number;
	    lower: string;
	    lowerName: string;
	    lowerLines: number;
	    place?: string;
	    county?: string;
	    lat: number;
	    lon: number;
	
	    static createFrom(source: any = {}) {
	        return new Districts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matched = source["matched"];
	        this.state = source["state"];
	        this.congressional = source["congressional"];
	        this.congress = source["congress"];
	        this.upper = source["upper"];
	        this.upperName = source["upperName"];
	        this.upperLines = source["upperLines"];
	        this.lower = source["lower"];
	        this.lowerName = source["lowerName"];
	        this.lowerLines = source["lowerLines"];
	        this.place = source["place"];
	        this.county = source["county"];
	        this.lat = source["lat"];
	        this.lon = source["lon"];
	    }
	}
	export class Link {
	    label: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new Link(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.url = source["url"];
	    }
	}
	export class Local {
	    place: string;
	    placeKind?: string;
	    county: string;
	    state: string;
	    placeUrl?: string;
	    countyUrl?: string;
	    legistar?: string;
	    suggested?: string;
	    council: sources.CouncilMember[];
	    notes: string[];
	
	    static createFrom(source: any = {}) {
	        return new Local(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.place = source["place"];
	        this.placeKind = source["placeKind"];
	        this.county = source["county"];
	        this.state = source["state"];
	        this.placeUrl = source["placeUrl"];
	        this.countyUrl = source["countyUrl"];
	        this.legistar = source["legistar"];
	        this.suggested = source["suggested"];
	        this.council = this.convertValues(source["council"], sources.CouncilMember);
	        this.notes = source["notes"];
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
	export class Office {
	    name: string;
	    address?: string;
	    phone?: string;
	    fax?: string;
	
	    static createFrom(source: any = {}) {
	        return new Office(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.address = source["address"];
	        this.phone = source["phone"];
	        this.fax = source["fax"];
	    }
	}
	export class Official {
	    id: string;
	    name: string;
	    office: string;
	    level: string;
	    chamber: string;
	    district: string;
	    party: string;
	    email: string;
	    phone: string;
	    address: string;
	    contactForm: string;
	    website: string;
	    photo: string;
	    state?: string;
	    maCode?: string;
	
	    static createFrom(source: any = {}) {
	        return new Official(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.office = source["office"];
	        this.level = source["level"];
	        this.chamber = source["chamber"];
	        this.district = source["district"];
	        this.party = source["party"];
	        this.email = source["email"];
	        this.phone = source["phone"];
	        this.address = source["address"];
	        this.contactForm = source["contactForm"];
	        this.website = source["website"];
	        this.photo = source["photo"];
	        this.state = source["state"];
	        this.maCode = source["maCode"];
	    }
	}
	export class Profile {
	    id: string;
	    name: string;
	    office: string;
	    level: string;
	    chamber: string;
	    district: string;
	    party: string;
	    email: string;
	    phone: string;
	    address: string;
	    contactForm: string;
	    website: string;
	    photo: string;
	    state?: string;
	    maCode?: string;
	    biography?: string;
	    offices: Office[];
	    social: Link[];
	    links: string[];
	    leadership?: string;
	    room?: string;
	    notes: string[];
	
	    static createFrom(source: any = {}) {
	        return new Profile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.office = source["office"];
	        this.level = source["level"];
	        this.chamber = source["chamber"];
	        this.district = source["district"];
	        this.party = source["party"];
	        this.email = source["email"];
	        this.phone = source["phone"];
	        this.address = source["address"];
	        this.contactForm = source["contactForm"];
	        this.website = source["website"];
	        this.photo = source["photo"];
	        this.state = source["state"];
	        this.maCode = source["maCode"];
	        this.biography = source["biography"];
	        this.offices = this.convertValues(source["offices"], Office);
	        this.social = this.convertValues(source["social"], Link);
	        this.links = source["links"];
	        this.leadership = source["leadership"];
	        this.room = source["room"];
	        this.notes = source["notes"];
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
	export class Result {
	    districts?: Districts;
	    officials: Official[];
	    notes: string[];
	    // Go type: time
	    at: any;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.districts = this.convertValues(source["districts"], Districts);
	        this.officials = this.convertValues(source["officials"], Official);
	        this.notes = source["notes"];
	        this.at = this.convertValues(source["at"], null);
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

export namespace sources {
	
	export class CouncilMember {
	    name: string;
	    title: string;
	    body: string;
	    email?: string;
	    until?: string;
	
	    static createFrom(source: any = {}) {
	        return new CouncilMember(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.title = source["title"];
	        this.body = source["body"];
	        this.email = source["email"];
	        this.until = source["until"];
	    }
	}
	export class Info {
	    id: string;
	    name: string;
	    level: string;
	    description: string;
	    homepage: string;
	    needsKey: boolean;
	    available: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.level = source["level"];
	        this.description = source["description"];
	        this.homepage = source["homepage"];
	        this.needsKey = source["needsKey"];
	        this.available = source["available"];
	    }
	}
	export class Progress {
	    source: string;
	    name: string;
	    status: string;
	    count: number;
	    new: number;
	    error?: string;
	    tookMs: number;
	
	    static createFrom(source: any = {}) {
	        return new Progress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.name = source["name"];
	        this.status = source["status"];
	        this.count = source["count"];
	        this.new = source["new"];
	        this.error = source["error"];
	        this.tookMs = source["tookMs"];
	    }
	}

}

export namespace update {
	
	export class Release {
	    version: string;
	    label: string;
	    prerelease: boolean;
	    published?: string;
	    page: string;
	    download: string;
	    file: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Release(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.label = source["label"];
	        this.prerelease = source["prerelease"];
	        this.published = source["published"];
	        this.page = source["page"];
	        this.download = source["download"];
	        this.file = source["file"];
	        this.size = source["size"];
	    }
	}

}

