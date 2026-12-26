export namespace config {
	
	export class Config {
	    rootDir: string;
	    wwwDir: string;
	    domainSuffix: string;
	    autoVirtualHosts: boolean;
	    sslEnabled: boolean;
	    webServer: string;
	    httpPort: number;
	    httpsPort: number;
	    mysqlPort: number;
	    postgresPort: number;
	    mongoPort: number;
	    redisPort: number;
	    mailpitPort: number;
	    activePHP: string;
	    activeNode: string;
	    isolatedMode: boolean;
	    startMinimized: boolean;
	    autoStartAll: boolean;
	    theme: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rootDir = source["rootDir"];
	        this.wwwDir = source["wwwDir"];
	        this.domainSuffix = source["domainSuffix"];
	        this.autoVirtualHosts = source["autoVirtualHosts"];
	        this.sslEnabled = source["sslEnabled"];
	        this.webServer = source["webServer"];
	        this.httpPort = source["httpPort"];
	        this.httpsPort = source["httpsPort"];
	        this.mysqlPort = source["mysqlPort"];
	        this.postgresPort = source["postgresPort"];
	        this.mongoPort = source["mongoPort"];
	        this.redisPort = source["redisPort"];
	        this.mailpitPort = source["mailpitPort"];
	        this.activePHP = source["activePHP"];
	        this.activeNode = source["activeNode"];
	        this.isolatedMode = source["isolatedMode"];
	        this.startMinimized = source["startMinimized"];
	        this.autoStartAll = source["autoStartAll"];
	        this.theme = source["theme"];
	    }
	}

}

export namespace dbstudio {
	
	export class ConnConfig {
	    driver: string;
	    host: string;
	    port: number;
	    user: string;
	    password: string;
	    database: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.driver = source["driver"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.password = source["password"];
	        this.database = source["database"];
	    }
	}
	export class DatabaseOverview {
	    name: string;
	    tables: number;
	    sizeMb: string;
	    collation: string;
	
	    static createFrom(source: any = {}) {
	        return new DatabaseOverview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.tables = source["tables"];
	        this.sizeMb = source["sizeMb"];
	        this.collation = source["collation"];
	    }
	}
	export class QueryResult {
	    columns: string[];
	    rows: string[][];
	    affectedRows: number;
	    durationMs: number;
	    message: string;
	    executedSql: string;
	
	    static createFrom(source: any = {}) {
	        return new QueryResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.columns = source["columns"];
	        this.rows = source["rows"];
	        this.affectedRows = source["affectedRows"];
	        this.durationMs = source["durationMs"];
	        this.message = source["message"];
	        this.executedSql = source["executedSql"];
	    }
	}
	export class Session {
	    id: string;
	    name: string;
	    driver: string;
	    host: string;
	    port: number;
	    user: string;
	    password: string;
	    database: string;
	    comment: string;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.driver = source["driver"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.password = source["password"];
	        this.database = source["database"];
	        this.comment = source["comment"];
	    }
	}
	export class TableInfo {
	    name: string;
	    engine: string;
	    rows: number;
	
	    static createFrom(source: any = {}) {
	        return new TableInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.engine = source["engine"];
	        this.rows = source["rows"];
	    }
	}

}

export namespace mail {
	
	export class Config {
	    enabled: boolean;
	    preset: string;
	    host: string;
	    port: number;
	    encryption: string;
	    username: string;
	    password: string;
	    hasPassword: boolean;
	    fromEmail: string;
	    fromName: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.preset = source["preset"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.encryption = source["encryption"];
	        this.username = source["username"];
	        this.password = source["password"];
	        this.hasPassword = source["hasPassword"];
	        this.fromEmail = source["fromEmail"];
	        this.fromName = source["fromName"];
	    }
	}

}

export namespace main {
	
	export class PHPExtResult {
	    iniPath: string;
	    extensions: runtime.PHPExtension[];
	
	    static createFrom(source: any = {}) {
	        return new PHPExtResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.iniPath = source["iniPath"];
	        this.extensions = this.convertValues(source["extensions"], runtime.PHPExtension);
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

export namespace packages {
	
	export class PackageItem {
	    id: string;
	    name: string;
	    version: string;
	    category: string;
	    description: string;
	    url: string;
	    destSubdir: string;
	    fileType: string;
	    installed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PackageItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.category = source["category"];
	        this.description = source["description"];
	        this.url = source["url"];
	        this.destSubdir = source["destSubdir"];
	        this.fileType = source["fileType"];
	        this.installed = source["installed"];
	    }
	}

}

export namespace runtime {
	
	export class PHPExtension {
	    name: string;
	    enabled: boolean;
	    rawLine: string;
	
	    static createFrom(source: any = {}) {
	        return new PHPExtension(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.enabled = source["enabled"];
	        this.rawLine = source["rawLine"];
	    }
	}
	export class VersionItem {
	    kind: string;
	    name: string;
	    version: string;
	    path: string;
	    active: boolean;
	
	    static createFrom(source: any = {}) {
	        return new VersionItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.path = source["path"];
	        this.active = source["active"];
	    }
	}

}

export namespace service {
	
	export class LogEntry {
	    timestamp: string;
	    source: string;
	    level: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new LogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = source["timestamp"];
	        this.source = source["source"];
	        this.level = source["level"];
	        this.message = source["message"];
	    }
	}
	export class ServiceInfo {
	    id: string;
	    name: string;
	    category: string;
	    version: string;
	    binaryPath: string;
	    status: string;
	    pid: number;
	    port: number;
	    enabled: boolean;
	    lastError?: string;
	    startedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new ServiceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.version = source["version"];
	        this.binaryPath = source["binaryPath"];
	        this.status = source["status"];
	        this.pid = source["pid"];
	        this.port = source["port"];
	        this.enabled = source["enabled"];
	        this.lastError = source["lastError"];
	        this.startedAt = source["startedAt"];
	    }
	}

}

export namespace ssl {
	
	export class CertInfo {
	    caPath: string;
	    certPath: string;
	    keyPath: string;
	    exists: boolean;
	    domains: string[];
	
	    static createFrom(source: any = {}) {
	        return new CertInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.caPath = source["caPath"];
	        this.certPath = source["certPath"];
	        this.keyPath = source["keyPath"];
	        this.exists = source["exists"];
	        this.domains = source["domains"];
	    }
	}

}

export namespace supporter {
	
	export class DonationLinks {
	    githubSponsors: string;
	    mayar: string;
	    lemonSqueezy: string;
	    saweria: string;
	    repoUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new DonationLinks(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.githubSponsors = source["githubSponsors"];
	        this.mayar = source["mayar"];
	        this.lemonSqueezy = source["lemonSqueezy"];
	        this.saweria = source["saweria"];
	        this.repoUrl = source["repoUrl"];
	    }
	}
	export class Status {
	    active: boolean;
	    tier: string;
	    tierLabel: string;
	    name: string;
	    source: string;
	    issuedAt: string;
	    activatedAt: string;
	    keyMask: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.tier = source["tier"];
	        this.tierLabel = source["tierLabel"];
	        this.name = source["name"];
	        this.source = source["source"];
	        this.issuedAt = source["issuedAt"];
	        this.activatedAt = source["activatedAt"];
	        this.keyMask = source["keyMask"];
	    }
	}

}

export namespace system {
	
	export class PortStatus {
	    port: number;
	    label: string;
	    inUse: boolean;
	    pid: number;
	    processName: string;
	
	    static createFrom(source: any = {}) {
	        return new PortStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.label = source["label"];
	        this.inUse = source["inUse"];
	        this.pid = source["pid"];
	        this.processName = source["processName"];
	    }
	}
	export class SystemInfo {
	    os: string;
	    arch: string;
	    numCpu: number;
	    tools: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new SystemInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.os = source["os"];
	        this.arch = source["arch"];
	        this.numCpu = source["numCpu"];
	        this.tools = source["tools"];
	    }
	}

}

export namespace tools {
	
	export class ProcEntry {
	    name: string;
	    command: string;
	    running: boolean;
	    pid: number;
	
	    static createFrom(source: any = {}) {
	        return new ProcEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.command = source["command"];
	        this.running = source["running"];
	        this.pid = source["pid"];
	    }
	}

}

export namespace updater {
	
	export class ReleaseInfo {
	    currentVersion: string;
	    latestVersion: string;
	    hasUpdate: boolean;
	    isPrerelease: boolean;
	    releaseUrl: string;
	    releaseNotes: string;
	    assetName: string;
	    assetUrl: string;
	    platformLabel: string;
	
	    static createFrom(source: any = {}) {
	        return new ReleaseInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.hasUpdate = source["hasUpdate"];
	        this.isPrerelease = source["isPrerelease"];
	        this.releaseUrl = source["releaseUrl"];
	        this.releaseNotes = source["releaseNotes"];
	        this.assetName = source["assetName"];
	        this.assetUrl = source["assetUrl"];
	        this.platformLabel = source["platformLabel"];
	    }
	}

}

export namespace vhost {
	
	export class Site {
	    name: string;
	    domain: string;
	    url: string;
	    path: string;
	    docRoot: string;
	    framework: string;
	    hasSSL: boolean;
	    phpBin: string;
	    proxyPort: number;
	    devCommand: string;
	    devRunning: boolean;
	    hasEnv: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Site(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.domain = source["domain"];
	        this.url = source["url"];
	        this.path = source["path"];
	        this.docRoot = source["docRoot"];
	        this.framework = source["framework"];
	        this.hasSSL = source["hasSSL"];
	        this.phpBin = source["phpBin"];
	        this.proxyPort = source["proxyPort"];
	        this.devCommand = source["devCommand"];
	        this.devRunning = source["devRunning"];
	        this.hasEnv = source["hasEnv"];
	    }
	}
	export class SyncResult {
	    sitesCount: number;
	    nginxWritten: number;
	    apacheWritten: number;
	    hostsUpdated: boolean;
	    hostsMessage: string;
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new SyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sitesCount = source["sitesCount"];
	        this.nginxWritten = source["nginxWritten"];
	        this.apacheWritten = source["apacheWritten"];
	        this.hostsUpdated = source["hostsUpdated"];
	        this.hostsMessage = source["hostsMessage"];
	        this.warnings = source["warnings"];
	    }
	}

}

