export namespace app {
	
	export class Config {
	    outDir: string;
	    deviceName: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outDir = source["outDir"];
	        this.deviceName = source["deviceName"];
	    }
	}
	export class PeerView {
	    name: string;
	    ip: string;
	    port: number;
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new PeerView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.ip = source["ip"];
	        this.port = source["port"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class Diagnosis {
	    adapters: string[];
	    peers: PeerView[];
	    hints: string[];
	
	    static createFrom(source: any = {}) {
	        return new Diagnosis(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.adapters = source["adapters"];
	        this.peers = this.convertValues(source["peers"], PeerView);
	        this.hints = source["hints"];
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
	export class HistoryItem {
	    id: string;
	    time: number;
	    direction: string;
	    peer: string;
	    names: string;
	    files: number;
	    bytes: number;
	    ok: boolean;
	    error?: string;
	    addr?: string;
	    list?: string[];
	    folder?: string;
	
	    static createFrom(source: any = {}) {
	        return new HistoryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.direction = source["direction"];
	        this.peer = source["peer"];
	        this.names = source["names"];
	        this.files = source["files"];
	        this.bytes = source["bytes"];
	        this.ok = source["ok"];
	        this.error = source["error"];
	        this.addr = source["addr"];
	        this.list = source["list"];
	        this.folder = source["folder"];
	    }
	}
	
	export class PreviewInfo {
	    count: number;
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new PreviewInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.total = source["total"];
	    }
	}
	export class ReceiveInfo {
	    name: string;
	    pin: string;
	    fingerprint: string;
	    port: number;
	    outDir: string;
	    addresses: string[];
	
	    static createFrom(source: any = {}) {
	        return new ReceiveInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.pin = source["pin"];
	        this.fingerprint = source["fingerprint"];
	        this.port = source["port"];
	        this.outDir = source["outDir"];
	        this.addresses = source["addresses"];
	    }
	}

}

