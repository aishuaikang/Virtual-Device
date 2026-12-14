export namespace config {
	
	export class AnalysisConfig {
	    enabled: boolean;
	    deviceID: string;
	    drone_count: number;
	    transport: string;
	    hosts: string[];
	    listen_host: string;
	    port: number;
	    reboot_offline_seconds: number;
	    empty_packet_probability: number;
	    o3_plus_o4_data_file?: string;
	
	    static createFrom(source: any = {}) {
	        return new AnalysisConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.deviceID = source["deviceID"];
	        this.drone_count = source["drone_count"];
	        this.transport = source["transport"];
	        this.hosts = source["hosts"];
	        this.listen_host = source["listen_host"];
	        this.port = source["port"];
	        this.reboot_offline_seconds = source["reboot_offline_seconds"];
	        this.empty_packet_probability = source["empty_packet_probability"];
	        this.o3_plus_o4_data_file = source["o3_plus_o4_data_file"];
	    }
	}
	export class BaseConfig {
	    enabled: boolean;
	    deviceID: number;
	    hosts: string[];
	    port: number;
	
	    static createFrom(source: any = {}) {
	        return new BaseConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.deviceID = source["deviceID"];
	        this.hosts = source["hosts"];
	        this.port = source["port"];
	    }
	}
	export class PrecisionDFConfig {
	    enabled: boolean;
	    host: string;
	    command_port: number;
	    data_port: number;
	    interval_ms: number;
	    bearing_deg: number;
	    compass_deg: number;
	    level_dbuv: number;
	    quality: number;
	
	    static createFrom(source: any = {}) {
	        return new PrecisionDFConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.host = source["host"];
	        this.command_port = source["command_port"];
	        this.data_port = source["data_port"];
	        this.interval_ms = source["interval_ms"];
	        this.bearing_deg = source["bearing_deg"];
	        this.compass_deg = source["compass_deg"];
	        this.level_dbuv = source["level_dbuv"];
	        this.quality = source["quality"];
	    }
	}
	export class DirectionalNarrowbandDefenseConfig {
	    enabled: boolean;
	    host: string;
	    port: number;
	    response_delay_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new DirectionalNarrowbandDefenseConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.response_delay_ms = source["response_delay_ms"];
	    }
	}
	export class DirectionalDefenseConfig {
	    enabled: boolean;
	    host: string;
	    port: number;
	    response_delay_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new DirectionalDefenseConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.response_delay_ms = source["response_delay_ms"];
	    }
	}
	export class OmnidirectionalDefenseConfig {
	    enabled: boolean;
	    deviceID: number;
	    hosts: string[];
	    port: number;
	    response_delay_ms: number;
	    fault_mode: string;
	    fault_channel: number;
	
	    static createFrom(source: any = {}) {
	        return new OmnidirectionalDefenseConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.deviceID = source["deviceID"];
	        this.hosts = source["hosts"];
	        this.port = source["port"];
	        this.response_delay_ms = source["response_delay_ms"];
	        this.fault_mode = source["fault_mode"];
	        this.fault_channel = source["fault_channel"];
	    }
	}
	export class JointDirectionSample {
	    deviceID: number;
	    reporting: boolean;
	    rssi: number;
	
	    static createFrom(source: any = {}) {
	        return new JointDirectionSample(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deviceID = source["deviceID"];
	        this.reporting = source["reporting"];
	        this.rssi = source["rssi"];
	    }
	}
	export class JointDirectionTarget {
	    model: string;
	    frequencies: number[];
	    faces: JointDirectionSample[];
	
	    static createFrom(source: any = {}) {
	        return new JointDirectionTarget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.model = source["model"];
	        this.frequencies = source["frequencies"];
	        this.faces = this.convertValues(source["faces"], JointDirectionSample);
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
	export class JointDirectionConfig {
	    enabled: boolean;
	    hop_interval_ms: number;
	    targets: JointDirectionTarget[];
	
	    static createFrom(source: any = {}) {
	        return new JointDirectionConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.hop_interval_ms = source["hop_interval_ms"];
	        this.targets = this.convertValues(source["targets"], JointDirectionTarget);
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
	export class DetectionConfig {
	    enabled: boolean;
	    deviceID: number;
	    drone_count: number;
	    host: string;
	    port: number;
	    heartbeat_interval: number;
	    reboot_offline_seconds: number;
	
	    static createFrom(source: any = {}) {
	        return new DetectionConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.deviceID = source["deviceID"];
	        this.drone_count = source["drone_count"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.heartbeat_interval = source["heartbeat_interval"];
	        this.reboot_offline_seconds = source["reboot_offline_seconds"];
	    }
	}
	export class GPS {
	    lat: number;
	    lng: number;
	
	    static createFrom(source: any = {}) {
	        return new GPS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lat = source["lat"];
	        this.lng = source["lng"];
	    }
	}
	export class PredefinedDrone {
	    serial: string;
	    model: string;
	    freq: number;
	    rssi: number;
	    drone_gps: GPS;
	    pilot_gps: GPS;
	    type: string;
	
	    static createFrom(source: any = {}) {
	        return new PredefinedDrone(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serial = source["serial"];
	        this.model = source["model"];
	        this.freq = source["freq"];
	        this.rssi = source["rssi"];
	        this.drone_gps = this.convertValues(source["drone_gps"], GPS);
	        this.pilot_gps = this.convertValues(source["pilot_gps"], GPS);
	        this.type = source["type"];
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
	export class Config {
	    min_push_speed: number;
	    max_push_speed: number;
	    predefined_drones: PredefinedDrone[];
	    random_drone_refresh_interval: number;
	    max_direction_change: number;
	    max_distance_from_center_point: number;
	    center_point: GPS;
	    analysis: AnalysisConfig;
	    detection: DetectionConfig;
	    detections: DetectionConfig[];
	    joint_direction: JointDirectionConfig;
	    fpv: BaseConfig;
	    omnidirectional_defense: OmnidirectionalDefenseConfig;
	    directional_defense: DirectionalDefenseConfig;
	    directional_narrowband_defense: DirectionalNarrowbandDefenseConfig;
	    precision_df: PrecisionDFConfig;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.min_push_speed = source["min_push_speed"];
	        this.max_push_speed = source["max_push_speed"];
	        this.predefined_drones = this.convertValues(source["predefined_drones"], PredefinedDrone);
	        this.random_drone_refresh_interval = source["random_drone_refresh_interval"];
	        this.max_direction_change = source["max_direction_change"];
	        this.max_distance_from_center_point = source["max_distance_from_center_point"];
	        this.center_point = this.convertValues(source["center_point"], GPS);
	        this.analysis = this.convertValues(source["analysis"], AnalysisConfig);
	        this.detection = this.convertValues(source["detection"], DetectionConfig);
	        this.detections = this.convertValues(source["detections"], DetectionConfig);
	        this.joint_direction = this.convertValues(source["joint_direction"], JointDirectionConfig);
	        this.fpv = this.convertValues(source["fpv"], BaseConfig);
	        this.omnidirectional_defense = this.convertValues(source["omnidirectional_defense"], OmnidirectionalDefenseConfig);
	        this.directional_defense = this.convertValues(source["directional_defense"], DirectionalDefenseConfig);
	        this.directional_narrowband_defense = this.convertValues(source["directional_narrowband_defense"], DirectionalNarrowbandDefenseConfig);
	        this.precision_df = this.convertValues(source["precision_df"], PrecisionDFConfig);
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

export namespace engine {
	
	export class DroneGroup {
	    module: string;
	    deviceIds: number[];
	    drones: mocks.DroneSnapshot[];
	
	    static createFrom(source: any = {}) {
	        return new DroneGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.module = source["module"];
	        this.deviceIds = source["deviceIds"];
	        this.drones = this.convertValues(source["drones"], mocks.DroneSnapshot);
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
	export class ModuleStatus {
	    name: string;
	    connected: boolean;
	    connectionCount: number;
	    sentCount: number;
	    lastActivityAt?: string;
	    clientAddresses?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ModuleStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.connected = source["connected"];
	        this.connectionCount = source["connectionCount"];
	        this.sentCount = source["sentCount"];
	        this.lastActivityAt = source["lastActivityAt"];
	        this.clientAddresses = source["clientAddresses"];
	    }
	}
	export class Status {
	    running: boolean;
	    modules: ModuleStatus[];
	    droneCount: number;
	    droneGroups?: DroneGroup[];
	    directionalDefense?: modules.DirectionalDefenseSnapshot;
	    directionalNarrowbandDefense?: modules.DirectionalNarrowbandDefenseSnapshot;
	    precisionDF?: modules.PrecisionDFSnapshot;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.modules = this.convertValues(source["modules"], ModuleStatus);
	        this.droneCount = source["droneCount"];
	        this.droneGroups = this.convertValues(source["droneGroups"], DroneGroup);
	        this.directionalDefense = this.convertValues(source["directionalDefense"], modules.DirectionalDefenseSnapshot);
	        this.directionalNarrowbandDefense = this.convertValues(source["directionalNarrowbandDefense"], modules.DirectionalNarrowbandDefenseSnapshot);
	        this.precisionDF = this.convertValues(source["precisionDF"], modules.PrecisionDFSnapshot);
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

export namespace main {
	
	export class LocationSearchResult {
	    displayName: string;
	    lat: number;
	    lng: number;
	
	    static createFrom(source: any = {}) {
	        return new LocationSearchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.displayName = source["displayName"];
	        this.lat = source["lat"];
	        this.lng = source["lng"];
	    }
	}

}

export namespace mocks {
	
	export class DroneSnapshot {
	    id: string;
	    serial?: string;
	    signalId?: string;
	    model: string;
	    protocol?: string;
	    freq: number;
	    rssi: number;
	    position?: config.GPS;
	    heading?: number;
	    speed?: number;
	    manual: boolean;
	    sampleAt?: string;
	    reportMode?: string;
	    reportHz?: number;
	
	    static createFrom(source: any = {}) {
	        return new DroneSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.serial = source["serial"];
	        this.signalId = source["signalId"];
	        this.model = source["model"];
	        this.protocol = source["protocol"];
	        this.freq = source["freq"];
	        this.rssi = source["rssi"];
	        this.position = this.convertValues(source["position"], config.GPS);
	        this.heading = source["heading"];
	        this.speed = source["speed"];
	        this.manual = source["manual"];
	        this.sampleAt = source["sampleAt"];
	        this.reportMode = source["reportMode"];
	        this.reportHz = source["reportHz"];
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

export namespace modules {
	
	export class DirectionalDefenseAmpStatus {
	    address: string;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DirectionalDefenseAmpStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.enabled = source["enabled"];
	    }
	}
	export class DirectionalDefenseFrequencyStatus {
	    address: string;
	    startFreqMHz: number;
	    endFreqMHz: number;
	    lastUpdatedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new DirectionalDefenseFrequencyStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.startFreqMHz = source["startFreqMHz"];
	        this.endFreqMHz = source["endFreqMHz"];
	        this.lastUpdatedAt = source["lastUpdatedAt"];
	    }
	}
	export class DirectionalDefensePTZStatus {
	    horizontalAngle: number;
	    pitchAngle: number;
	    action?: string;
	    horizontalSpeed: number;
	    verticalSpeed: number;
	    locateHorizontalSpeed: number;
	    locateVerticalSpeed: number;
	    presetSaved: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DirectionalDefensePTZStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.horizontalAngle = source["horizontalAngle"];
	        this.pitchAngle = source["pitchAngle"];
	        this.action = source["action"];
	        this.horizontalSpeed = source["horizontalSpeed"];
	        this.verticalSpeed = source["verticalSpeed"];
	        this.locateHorizontalSpeed = source["locateHorizontalSpeed"];
	        this.locateVerticalSpeed = source["locateVerticalSpeed"];
	        this.presetSaved = source["presetSaved"];
	    }
	}
	export class DirectionalDefenseSourceStatus {
	    address: string;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DirectionalDefenseSourceStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.address = source["address"];
	        this.enabled = source["enabled"];
	    }
	}
	export class DirectionalDefenseSnapshot {
	    listening: boolean;
	    listenAddress: string;
	    activeConnections: number;
	    clientAddresses: string[];
	    heartbeatCount: number;
	    receivedFrames: number;
	    sentFrames: number;
	    lastCommand?: string;
	    lastCommandDetail?: string;
	    lastActivityAt?: string;
	    lastError?: string;
	    signalSources: DirectionalDefenseSourceStatus[];
	    widebandConfigs: DirectionalDefenseFrequencyStatus[];
	    narrowbandAmps: DirectionalDefenseAmpStatus[];
	    ptz: DirectionalDefensePTZStatus;
	
	    static createFrom(source: any = {}) {
	        return new DirectionalDefenseSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.listening = source["listening"];
	        this.listenAddress = source["listenAddress"];
	        this.activeConnections = source["activeConnections"];
	        this.clientAddresses = source["clientAddresses"];
	        this.heartbeatCount = source["heartbeatCount"];
	        this.receivedFrames = source["receivedFrames"];
	        this.sentFrames = source["sentFrames"];
	        this.lastCommand = source["lastCommand"];
	        this.lastCommandDetail = source["lastCommandDetail"];
	        this.lastActivityAt = source["lastActivityAt"];
	        this.lastError = source["lastError"];
	        this.signalSources = this.convertValues(source["signalSources"], DirectionalDefenseSourceStatus);
	        this.widebandConfigs = this.convertValues(source["widebandConfigs"], DirectionalDefenseFrequencyStatus);
	        this.narrowbandAmps = this.convertValues(source["narrowbandAmps"], DirectionalDefenseAmpStatus);
	        this.ptz = this.convertValues(source["ptz"], DirectionalDefensePTZStatus);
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
	
	export class DirectionalNarrowbandDefenseSnapshot {
	    listening: boolean;
	    connected: boolean;
	    listenAddress: string;
	    activeConnections: number;
	    clientAddresses: string[];
	    receivedFrames: number;
	    sentFrames: number;
	    outputMask: number;
	    lastCommand?: string;
	    lastActivityAt?: string;
	    lastError?: string;

	    static createFrom(source: any = {}) {
	        return new DirectionalNarrowbandDefenseSnapshot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.listening = source["listening"];
	        this.connected = source["connected"];
	        this.listenAddress = source["listenAddress"];
	        this.activeConnections = source["activeConnections"];
	        this.clientAddresses = source["clientAddresses"];
	        this.receivedFrames = source["receivedFrames"];
	        this.sentFrames = source["sentFrames"];
	        this.outputMask = source["outputMask"];
	        this.lastCommand = source["lastCommand"];
	        this.lastActivityAt = source["lastActivityAt"];
	        this.lastError = source["lastError"];
	    }
	}
	export class PrecisionDFSnapshot {
	    listening: boolean;
	    commandAddress: string;
	    dataAddress: string;
	    commandConnected: boolean;
	    dataConnected: boolean;
	    clientAddresses: string[];
	    running: boolean;
	    mode: string;
	    taskID: number;
	    frequencyHz: number;
	    receivedCommands: number;
	    sentFrames: number;
	    iqBytes: number;
	    lastCommand?: string;
	    lastActivityAt?: string;
	    lastError?: string;
	
	    static createFrom(source: any = {}) {
	        return new PrecisionDFSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.listening = source["listening"];
	        this.commandAddress = source["commandAddress"];
	        this.dataAddress = source["dataAddress"];
	        this.commandConnected = source["commandConnected"];
	        this.dataConnected = source["dataConnected"];
	        this.clientAddresses = source["clientAddresses"];
	        this.running = source["running"];
	        this.mode = source["mode"];
	        this.taskID = source["taskID"];
	        this.frequencyHz = source["frequencyHz"];
	        this.receivedCommands = source["receivedCommands"];
	        this.sentFrames = source["sentFrames"];
	        this.iqBytes = source["iqBytes"];
	        this.lastCommand = source["lastCommand"];
	        this.lastActivityAt = source["lastActivityAt"];
	        this.lastError = source["lastError"];
	    }
	}

}

