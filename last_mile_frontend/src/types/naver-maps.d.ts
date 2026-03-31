declare global {
    interface Window {
      naver: typeof naver;
    }
    namespace naver.maps {
      class Map {
        constructor(el: HTMLElement, opts: object);
        setCenter(latLng: LatLng): void;
      }
      class LatLng {
        constructor(lat: number, lng: number);
      }
      class Polyline {
        constructor(opts: object);
        setMap(map: Map | null): void;
      }
      class Marker {
        constructor(opts: object);
        setPosition(latLng: LatLng): void;
        setMap(map: Map | null): void;
      }
      class Point {
        constructor(x: number, y: number);
      }
      namespace Event {
        function addListener(
          target: object,
          eventName: string,
          listener: (e: { coord: { lat(): number; lng(): number } }) => void
        ): void;
      }
    }
  }
  
  export {};